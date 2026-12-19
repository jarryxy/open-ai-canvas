import type { NarrationVideoPreparation } from "@/services/api/narration";

type Names = Record<string, string>;
type Mention = { offset: number; text: string; name: string; id: string; slot?: number; numbered: boolean };

export function narrationMentionToken(names: Names, id: string, title: string) {
    if (id === "continuation") return "@[上一段尾帧]";
    const label = names[title] === id ? title : Object.keys(names).find((key) => key.startsWith(title + " · ") && names[key] === id);
    return label ? `@[${label}]` : undefined;
}

// The server supplies the shot's unambiguous names, including the selected look's parent.
// Match longer names even if their picture was omitted, so a shorter name cannot take over.
export function narrationMentions(body: string, names: Names, refs: NarrationVideoPreparation["references"] = [], audible = false) {
    const keys = Object.keys(names)
        .filter((name) => !name.startsWith("@[") && Array.from(name).length >= 2 && body.includes(name))
        .sort((a, b) => b.length - a.length);
    const slots = new Map(refs.map((ref, i) => [ref.id, i + 1]));
    const special = /@\[([^\]\r\n]+)\]|@?(?:参考图|图)\s*([0-9]+)/y;
    const quote = /“[^”\n]*”|"[^"\n]*"|「[^」\n]*」/y;
    const matches: Mention[] = [];
    let rendered = "";
    for (let offset = 0; offset < body.length;) {
        if (audible) {
            quote.lastIndex = offset;
            const quoted = quote.exec(body)?.[0];
            if (quoted) {
                rendered += quoted.replace(/@\[([^\]\r\n]+)\]/g, "$1");
                offset += quoted.length;
                continue;
            }
        }
        special.lastIndex = offset;
        const match = special.exec(body);
        const text = match?.[0] ?? keys.find((key) => body.startsWith(key, offset));
        if (!text) {
            rendered += body[offset++];
            continue;
        }
        const name = match?.[1] ?? text;
        const numbered = !!match?.[2];
        const id = numbered ? refs[Number(match[2]) - 1]?.id : Object.hasOwn(names, text) ? names[text] : Object.hasOwn(names, name) ? names[name] : "";
        const slot = slots.get(id);
        if (id) matches.push({ offset, text, name, id, slot, numbered });
        offset += text.length;
        rendered += name;
        if (slot && !numbered && !body.startsWith("（参考图", offset) && !body.startsWith("(参考图", offset)) rendered += `（参考图${slot}）`;
    }
    return { matches, rendered };
}
