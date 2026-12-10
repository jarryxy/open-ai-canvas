import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { App, Button, Checkbox, Modal, Progress, Select } from "antd";
import { Mic, MicOff, Pause, Play, Square, Upload, X } from "lucide-react";

import { ModelPicker } from "@/components/model-picker";
import { useVoiceRecording } from "@/hooks/use-voice-recording";
import { useUserStore } from "@/stores/use-user-store";
import { listVoiceProfiles } from "@/services/api/projects";
import { generateCharacterVoiceSample } from "@/services/character-voice";
import { getResourceAccess, resolveResourceAccessURL, resourceStorageKey, uploadResourceFile } from "@/services/api/resources";
import { useConfigStore } from "@/stores/use-config-store";

export type VoiceCharacter = { id: string; kind: string; parentId?: string; name: string; voiceInstructions?: string; voiceProfileId?: string; voiceSampleResourceId?: string };
export type VoiceSelection = { voiceProfileId?: string; sampleResourceId?: string; voiceName?: string };
export type CharacterVoiceActions<T extends VoiceCharacter> = {
    source: string;
    bind: (cast: T, selection: VoiceSelection) => Promise<{ affectedSegments: number }>;
    clear: (cast: T) => Promise<{ affectedSegments: number }>;
    defaultInstructions?: (cast: T) => string;
    emptyLabel: string;
    clearedLabel: string;
};
const MAX_SAMPLE_BYTES = 20 * 1024 * 1024;
const MAX_RECORD_SECONDS = 30;
const AUDIO_ACCEPT = "audio/mpeg,audio/mp3,audio/wav,audio/x-wav,audio/mp4,audio/x-m4a,audio/aac,audio/flac,audio/ogg,audio/webm,.mp3,.wav,.m4a,.aac,.flac,.ogg,.opus,.webm";

async function generateAndBindCastVoice<T extends VoiceCharacter>(actions: CharacterVoiceActions<T>, cast: T, config: ReturnType<typeof useConfigStore.getState>["config"], audioModel: string, voiceInstructions = cast.voiceInstructions) {
    const instructions = voiceInstructions?.trim() || actions.defaultInstructions?.(cast).trim() || "";
    const resourceId = await generateCharacterVoiceSample(cast.name, instructions, config, audioModel, actions.source);
    return actions.bind(cast, { sampleResourceId: resourceId, voiceName: `${cast.name}·生成音色` });
}

/** 试听服务端的声音样本；换样本或卸载时停止播放。 */
function useSamplePlayer(resourceId: string) {
    const { message } = App.useApp();
    const audioRef = useRef<HTMLAudioElement | null>(null);
    const requestRef = useRef(0);
    const [playing, setPlaying] = useState(false);
    useEffect(() => {
        setPlaying(false);
        return () => {
            requestRef.current++;
            const audio = audioRef.current;
            if (audio) {
                audio.onended = null;
                audio.onerror = null;
                audio.pause();
                audio.removeAttribute("src");
                audio.load();
            }
            audioRef.current = null;
        };
    }, [resourceId]);
    const toggle = async () => {
        if (!resourceId) return;
        const audio = audioRef.current || (audioRef.current = new Audio());
        const version = ++requestRef.current;
        if (playing) {
            audio.pause();
            setPlaying(false);
            return;
        }
        setPlaying(true);
        try {
            const access = await getResourceAccess(resourceStorageKey(resourceId), "display", "playback");
            if (version !== requestRef.current) return;
            audio.src = resolveResourceAccessURL(access.url);
            audio.onended = () => setPlaying(false);
            audio.onerror = () => {
                setPlaying(false);
                message.error("声音样本播放失败，请重试");
            };
            await audio.play();
            if (version !== requestRef.current) audio.pause();
        } catch (error) {
            if (version !== requestRef.current) return;
            setPlaying(false);
            message.error(error instanceof Error ? error.message : "声音样本播放失败");
        }
    };
    return { playing, toggle };
}

/** 卡片与参考面板共用声音状态和试听入口。 */
export function CastVoicePreview({ resourceId, name }: { resourceId?: string; name: string }) {
    const player = useSamplePlayer(resourceId || "");
    return (
        <button
            type="button"
            className="drama-voice-preview"
            disabled={!resourceId}
            aria-label={resourceId ? `${player.playing ? "暂停" : "试听"}${name}的音频` : `${name}未绑定音频`}
            onClick={(event) => {
                event.stopPropagation();
                void player.toggle();
            }}
        >
            {player.playing ? <Pause className="size-3.5" /> : resourceId ? <Play className="size-3.5" /> : <MicOff className="size-3.5" />}
            {resourceId ? (player.playing ? "暂停试听" : "有音频 · 试听") : "无音频"}
        </button>
    );
}

export function CharacterVoiceField<T extends VoiceCharacter>({ cast, actions, disabled = false, voiceInstructions, onChanged }: { cast: T; actions: CharacterVoiceActions<T>; disabled?: boolean; voiceInstructions?: string; onChanged: () => void }) {
    const userId = useUserStore((state) => state.user?.id);
    const profileKey = ["voice-profiles", userId] as const;
    const { message } = App.useApp();
    const aiConfig = useConfigStore((state) => state.config);
    const [audioModel, setAudioModel] = useState(aiConfig.audioModel);
    const queryClient = useQueryClient();
    const fileRef = useRef<HTMLInputElement>(null);
    const profilesQuery = useQuery({ queryKey: profileKey, queryFn: listVoiceProfiles, staleTime: 60_000 });
    // 仅列出有音频样本可试听的声音。
    const profiles = (profilesQuery.data?.profiles || []).filter((profile) => profile.status === "active" && profile.sampleResourceId);
    const current = profiles.find((profile) => profile.id === cast.voiceProfileId);
    const sampleId = cast.voiceSampleResourceId || "";
    const player = useSamplePlayer(sampleId);
    const done = (result: { affectedSegments: number }, text: string) => {
        message.success(result.affectedSegments ? `${text}；${result.affectedSegments} 个剧情段的视频需重新生成` : text);
        void queryClient.invalidateQueries({ queryKey: profileKey });
        onChanged();
    };
    const bind = useMutation({
        mutationFn: (input: { voiceProfileId?: string; sampleResourceId?: string; voiceName?: string }) => actions.bind(cast, input),
        onSuccess: (result) => done(result, "已指定角色声音"),
        onError: (error) => message.error(error instanceof Error ? error.message : "指定声音失败"),
    });
    const upload = useMutation({
        mutationFn: async ({ file, name }: { file: Blob; name: string }) => {
            const resource = await uploadResourceFile(file, "audio", { fileName: name });
            return actions.bind(cast, { sampleResourceId: resource.id, voiceName: name.replace(/\.[^.]+$/, "").slice(0, 60) });
        },
        onSuccess: (result) => done(result, "已上传并指定角色声音"),
        onError: (error) => message.error(error instanceof Error ? error.message : "上传失败"),
    });
    const generate = useMutation({
        mutationFn: () => generateAndBindCastVoice(actions, cast, aiConfig, audioModel, voiceInstructions),
        onSuccess: (result) => done(result, "已根据声线生成并绑定音色"),
        onError: (error) => message.error(error instanceof Error ? error.message : "生成音色失败"),
    });
    const clear = useMutation({
        mutationFn: () => actions.clear(cast),
        onSuccess: (result) => done(result, actions.clearedLabel),
        onError: (error) => message.error(error instanceof Error ? error.message : "清除失败"),
    });
    const busy = disabled || bind.isPending || upload.isPending || clear.isPending || generate.isPending;
    const recorder = useVoiceRecording({
        maxDuration: MAX_RECORD_SECONDS,
        onComplete: (blob) => {
            const extension = blob.type.includes("ogg") ? "ogg" : blob.type.includes("mp4") ? "m4a" : "webm";
            upload.mutate({ file: blob, name: `${cast.name}录音.${extension}` });
        },
    });
    useEffect(() => recorder.cancel, [cast.id, recorder.cancel]);
    const recording = recorder.state !== "idle";
    const finishRecording = () => recorder.stop();
    return (
        <div className="drama-voice">
            <div className="drama-voice-current">
                <button type="button" className="drama-voice-play" disabled={!sampleId} aria-label={sampleId ? `${player.playing ? "暂停" : "试听"}${cast.name}的声音` : "未指定声音样本"} onClick={() => void player.toggle()}>
                    {player.playing ? <Pause className="size-3.5" /> : sampleId ? <Play className="size-3.5" /> : <Mic className="size-3.5" />}
                </button>
                <span className="min-w-0 flex-1 truncate">{sampleId ? current?.name || "已指定声音样本" : actions.emptyLabel}</span>
                {sampleId ? <Button size="small" type="text" icon={<X className="size-3.5" />} loading={clear.isPending} disabled={busy && !clear.isPending} aria-label="清除角色声音" onClick={() => clear.mutate()} /> : null}
            </div>
            {recording ? (
                <div className="drama-voice-recording" role="status">
                    <span className="drama-voice-dot" aria-hidden="true" />
                    正在录音 {Math.floor(recorder.duration)} / {MAX_RECORD_SECONDS} 秒
                    <span className="flex-1" />
                    <Button size="small" onClick={() => recorder.cancel()}>
                        取消
                    </Button>
                    <Button size="small" type="primary" icon={<Square className="size-3" />} onClick={() => void finishRecording()}>
                        完成
                    </Button>
                </div>
            ) : (
                <div className="grid gap-2">
                    <div className="drama-voice-actions">
                        <Select
                            size="small"
                            className="min-w-0 flex-1"
                            value={current?.id ?? null}
                            placeholder={profilesQuery.isLoading ? "正在读取声音库…" : profiles.length ? "从声音库选择" : "声音库里还没有样本"}
                            options={profiles.map((profile) => ({ value: profile.id, label: profile.name }))}
                            disabled={busy || !profiles.length}
                            showSearch
                            optionFilterProp="label"
                            aria-label="从声音库选择"
                            onChange={(id: string | null) => {
                                if (id && id !== cast.voiceProfileId) bind.mutate({ voiceProfileId: id });
                            }}
                        />
                        <Button size="small" icon={<Upload className="size-3.5" />} loading={upload.isPending} disabled={busy && !upload.isPending} onClick={() => fileRef.current?.click()}>
                            上传
                        </Button>
                        <Button
                            size="small"
                            icon={<Mic className="size-3.5" />}
                            disabled={busy || recorder.starting}
                            loading={recorder.starting}
                            onClick={() =>
                                void recorder.start().catch(() => {
                                    message.error("无法使用麦克风，请检查浏览器权限");
                                })
                            }
                        >
                            录制
                        </Button>
                    </div>
                    <Button block size="small" type="dashed" loading={generate.isPending} disabled={busy} onClick={() => generate.mutate()}>
                        根据声线生成并绑定
                    </Button>
                    <ModelPicker config={aiConfig} value={audioModel} capability="audio" fullWidth showSelectedPrice={false} showOptionPrices={false} placeholder="选择音频模型" onChange={setAudioModel} />
                </div>
            )}
            {recorder.error ? <p className="drama-voice-error">{recorder.error}</p> : null}
            <input
                ref={fileRef}
                type="file"
                accept={AUDIO_ACCEPT}
                className="hidden"
                aria-label={`上传${cast.name}的声音样本`}
                onChange={(event) => {
                    const file = event.target.files?.[0];
                    event.target.value = "";
                    if (!file) return;
                    if (file.size > MAX_SAMPLE_BYTES) {
                        message.warning("声音样本不超过 20MB，建议 5–15 秒");
                        return;
                    }
                    upload.mutate({ file, name: file.name });
                }}
            />
        </div>
    );
}

export function CharacterBatchVoiceDialog<T extends VoiceCharacter>({ casts, actions, onClose, onChanged }: { casts: T[]; actions: CharacterVoiceActions<T>; onClose: () => void; onChanged: () => void }) {
    const generating = useRef(false);
    const client = useQueryClient();
    const { message } = App.useApp();
    const config = useConfigStore((state) => state.config);
    const [audioModel, setAudioModel] = useState(config.audioModel);
    const candidates = casts.filter((cast) => cast.kind === "character" && !cast.parentId);
    const [selected, setSelected] = useState(() => candidates.filter((cast) => !cast.voiceSampleResourceId).map((cast) => cast.id));
    const [running, setRunning] = useState(false);
    const [completed, setCompleted] = useState(0);
    const [failures, setFailures] = useState<Array<{ name: string; message: string }>>([]);
    const toggle = (id: string, checked: boolean) => setSelected((current) => (checked ? [...new Set([...current, id])] : current.filter((value) => value !== id)));
    const start = async () => {
        if (!selected.length) {
            message.warning("请至少选择一个角色");
            return;
        }
        if (!audioModel.trim()) {
            message.warning("请先选择音频模型");
            return;
        }
        if (generating.current) return;
        generating.current = true;
        setRunning(true);
        setCompleted(0);
        setFailures([]);
        for (const id of selected) {
            const cast = candidates.find((item) => item.id === id);
            if (!cast) continue;
            try {
                await generateAndBindCastVoice(actions, cast, config, audioModel);
            } catch (error) {
                setFailures((current) => [...current, { name: cast.name, message: error instanceof Error ? error.message : "生成失败" }]);
            } finally {
                setCompleted((current) => current + 1);
            }
        }
        generating.current = false;
        setRunning(false);
        void client.invalidateQueries({ queryKey: ["voice-profiles"] });
        onChanged();
        message.success("批量音色生成完成");
    };
    return (
        <Modal
            open
            title="批量生成角色音色"
            onCancel={running ? undefined : onClose}
            closable={!running}
            maskClosable={!running}
            destroyOnClose
            footer={
                running
                    ? null
                    : [
                          <Button key="cancel" onClick={onClose}>
                              取消
                          </Button>,
                          <Button key="start" type="primary" onClick={() => void start()}>
                              开始生成
                          </Button>,
                      ]
            }
        >
            <div className="space-y-3">
                <ModelPicker config={config} value={audioModel} capability="audio" fullWidth showSelectedPrice={false} showOptionPrices={false} placeholder="选择音频模型" onChange={setAudioModel} />
                <div className="flex items-center justify-between text-xs text-[var(--muted-foreground)]">
                    <span>已有声音样本的角色默认跳过，可重新勾选覆盖。</span>
                    <Button type="link" size="small" disabled={running} onClick={() => setSelected(selected.length === candidates.length ? [] : candidates.map((cast) => cast.id))}>
                        全选/清空
                    </Button>
                </div>
                <div className="max-h-64 space-y-2 overflow-y-auto rounded-lg border border-[var(--border)] p-3">
                    {candidates.map((cast) => (
                        <Checkbox disabled={running} key={cast.id} checked={selected.includes(cast.id)} onChange={(event) => toggle(cast.id, event.target.checked)}>
                            {cast.name}
                            {cast.voiceSampleResourceId ? " · 已有样本" : ""}
                        </Checkbox>
                    ))}
                </div>
                {running ? <Progress percent={selected.length ? Math.round((completed / selected.length) * 100) : 0} status={failures.length ? "exception" : "active"} /> : null}
                {failures.length ? (
                    <div className="space-y-1 text-xs text-red-500">
                        {failures.map((failure) => (
                            <div key={failure.name}>
                                {failure.name}：{failure.message}
                            </div>
                        ))}
                    </div>
                ) : null}
            </div>
        </Modal>
    );
}
