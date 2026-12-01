---
name: yingce-drama
description: 使用影策 yingce CLI 在画布中组织短剧设定、剧本、角色参考和分镜媒体，保持角色及镜头连续性并逐项生成、审片和交付。适用于影策短剧创作，不代替未开放的制作台同步或自动整剧功能。
---

# 影策短剧创作

先运行 `yingce capabilities --json` 与 `yingce --help`。当前发行版支持制作台作品读取、草稿创建和受版本检查的编辑，以及画布文本文件的三方同步；这些是不同入口。不要调用尚未开放的制作台计费 `release`，也不把画布文本同步说成制作台同步。工作流只能排序已经冻结的报价，不能把未来生成素材引用提前定价。

## 创作组织

明确作品目标、画幅、集数、每集时长及预算。已有小说、脚本、分镜和角色资产应先读取并复用；只有影响当前步骤的缺项才需要澄清。

采用稳定 key 组织画布，例如 `story/setting`、`episodes/01/script`、`cast/hero/base`、`shots/01/001/image`、`shots/01/001/video`。key 不随标题改变；远端 ID 来自 CLI 返回，不从文件名推断。

1. 先保存设定和本集剧本为文本节点，保留人物关系、事件因果及本集承接。段落拆分服务于实际叙事，不为了填满固定镜头数。
2. 上传用户已有角色、场景和道具素材。角色名称、服装、发型、道具和场景方位建立明确引用，每个镜头只使用需要的参考。
3. 每镜明确画面动作、景别、机位、时长、声音与承接关系，再保存图片或视频节点的 `generationSpec`。同一角色跨镜使用同一批准的参考资产。
4. 逐镜报价并在用户已有授权范围内提交。上游参考未生成时不猜测其 resource ID，不伪造整集固定报价。
5. 下载并审片，检查动作是否可见、台词与口型、角色身份、时空连续性和片尾动作。重拍先明确改动范围，只改受影响节点，再重新报价；保留已通过素材。

## CLI 使用与恢复

认证、上传和画布生成均走 `yingce`。首次登录由用户在影策网页授权；生成需 `generation.submit`，每次提交带 `--max-cost`。不得把渠道密钥、Cookie 或 token 放到剧本、节点 JSON 或工作目录。

常用命令：

```bash
yingce canvas list --json
yingce workspace bind --canvas CANVAS_ID
yingce asset upload ./hero.png --key cast/hero/base --json
yingce node create --input-file ./shot-node.json --json
yingce generation quote --key shots/01/001/video --json
yingce generation submit --quote-id QUOTE_ID --max-cost 预算积分 --json
yingce task wait TASK_ID --timeout 180s --output ./out/E01 --json
```

命令中的 ID 和预算必须替换为实际返回和已获授权的值。创建剧本节点不会启动生成。退出码 20 时继续等待同一任务；8 时用 `operation resume` 查询原操作，不重新提交新任务。网页编辑冲突通过重读和字段合并解决，不能自动强制覆盖。

## 制作台与本地文件

`drama init --input-file project.json` 创建未开拍草稿；文件可含 name、chapters（title/text）、sourceFormat、settings。`drama list/status` 读取作品；`drama episode/cast/chapter/shot list/show` 读取对象，返回 hash。cast 支持 create/update，episode/chapter 支持 update；更新带 `--expected-hash`，使用现有业务字段。`drama pause` 暂停；`drama export --format assets|jianying --episode ID --output archive.zip` 导出实际已有产物。CLI 不绕过批准/开拍状态。

本地文本同步仅作用于画布 text 节点。在 `.yingce/project.json` 的已有绑定中设置 `syncMode: "canvas"`，并列出 `entries: [{"key":"episodes/01/script","objectType":"text","file":"story/E01.md","title":"第一集剧本"}]`。当前按整文件同步，不支持 sectionId。先 `drama diff`，再明确选择 `drama push` 或 `drama pull`；本地/远端都改过会返回冲突，并在私有状态目录保留 base/local/remote 对照。不要删除基线来绕过冲突；缺文件不会删除远端。

解决双方内容冲突时使用 `--resolution-file`，JSON 为 `{"entries":[{"key":"episodes/01/script","choice":"local","baseHash":"diff返回值","localHash":"diff返回值","remoteHash":"diff返回值"}]}`。选 local 用 push，选 remote 用 pull；手工合并后重新 diff 再选择 local。三种 hash 必须匹配当前快照，不能强制覆盖新的网页修改。

本地审片可用 `media probe FILE`、`media frames FILE --output NEW_DIRECTORY --max-frames 12`。`media compose --input-file files.json --output episode.mp4` 仅做兼容编码的顺序流复制；清单形如 `{"files":["shot01.mp4","shot02.mp4"]}`，不能代替精剪、字幕或音轨混合。

交付列出画布、已完成镜头及本地媒体，明确未生成、失败、待审和未合成项。只有存在真实可播放成片并完成验收时，才报告整集完成。
