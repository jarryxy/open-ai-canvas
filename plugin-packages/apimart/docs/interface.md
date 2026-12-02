# ApiMart 异步图片 接口字段

## 协议身份

- 插件 ID：`apimart`。
- Provider ID：`apimart-image`。
- 能力：`image`。
- 默认 Base URL：`https://api.apimart.ai`。
- 鉴权驱动：`bearer`。
- 创建：`POST /v1/images/generations`。
- 查询：`GET /v1/tasks/{{taskId}}`。

## 配置字段

| 字段 | 类型 | 必填 | 含义 |
| --- | --- | --- | --- |
| `apiKey` | secret | 是 | API Key |

## 统一字段映射

| 统一字段 | 类型 | 必填 | 上游映射 | 说明 |
| --- | --- | --- | --- | --- |
| `model` | string | 是 | `model` | 目录配置的 ApiMart 上游模型 ID。 |
| `prompt` | string | 是 | `prompt` | 图片生成或编辑提示词。 |
| `images` | media[] | 否 | `image_urls` | 按顺序发送参考图 URL 或 Data URI；不支持蒙版。 |
| `imageCount` | integer | 否 | `n` | Nano banana 2.1 官方版支持 1–4 张，其余模型仅 1 张。 |
| `aspectRatio` | string | 否 | `size` | 宽高比；可用值由目录逐模型限定。 |
| `resolution` | string | 否 | `resolution` | 独立分辨率档位，不映射到 quality。 |
| `providerOptions` | object | 否 | `output_format` | Seedream 可通过 apimart-image.output_format 选择 png 或 jpeg。 |

## 上游请求模板逐字段清单

下表由插件请求模板生成，覆盖 body、query、headers 和 multipart 文件声明中的每个字段。

| 上游位置 | 值或转换表达式 |
| --- | --- |
| `create.method` | `"POST"` |
| `create.path` | `"/v1/images/generations"` |
| `create.contentType` | `"application/json"` |
| `create.body.model` | `{"$ref":"request.model"}` |
| `create.body.prompt` | `{"$ref":"request.prompt"}` |
| `create.body.n` | `{"$coalesce":[{"$ref":"request.output.count"},1]}` |
| `create.body.size` | `{"$omitEmpty":{"$ref":"request.output.aspectRatio"}}` |
| `create.body.resolution` | `{"$omitEmpty":{"$if":{"condition":{"$in":[{"$ref":"request.model"},["gpt-image-2"]]},"then":{"$lower":{"$ref":"request.output.resolution"}},"else":{"$upper":{"$lower":{"$ref":"request.output.resolution"}}}}}}` |
| `create.body.image_urls` | `{"$omitEmpty":{"$map":{"from":{"$sortByOrder":{"$ref":"request.images"}},"as":"media","in":{"$ref":"media.value"}}}}` |
| `create.body.output_format` | `{"$omitEmpty":{"$if":{"condition":{"$in":[{"$ref":"request.model"},["seedream-5-5","seedream-5-0-pro"]]},"then":{"$ref":"request.providerOptions.apimart-image.output_format"},"else":null}}}` |
| `poll.method` | `"GET"` |
| `poll.path` | `"/v1/tasks/{{taskId}}"` |
| `poll.query.language` | `"zh"` |

## Provider 扩展键

- `providerOptions.apimart-image.output_format`

动态模型或工作流允许使用文档声明的完整 `parameters/input/extra_body` 对象；该对象是协议本身的开放 schema，不会被宿主裁剪。

## 响应映射逐字段清单

| 映射位置 | 上游路径或转换表达式 |
| --- | --- |
| `response.taskId` | `{"$coalesce":[{"$ref":"response.data.0.task_id"},{"$ref":"response.data.id"},{"$ref":"taskId"}]}` |
| `response.status` | `{"$if":{"condition":{"$ne":[{"$coalesce":[{"$ref":"response.code"},200]},200]},"then":"failed","else":{"$coalesce":[{"$ref":"response.data.status"},{"$ref":"response.data.0.status"},"pending"]}}}` |
| `response.message` | `{"$coalesce":[{"$ref":"response.data.error.message"},{"$ref":"response.error.message"},{"$ref":"response.message"}]}` |
| `response.errorPaths[0]` | `"error.code"` |
| `response.images` | `{"$if":{"condition":{"$eq":[{"$ref":"response.data.status"},"completed"]},"then":{"$ref":"response.data.result.images.0.url"},"else":null}}` |
| `response.usage` | `{"$ref":"response.data.usage"}` |
| `response.resultEphemeral` | `true` |

## 响应与错误

插件把上游 task/status/text/media/usage 映射为统一结果。临时媒体 URL 标记为 ephemeral，由宿主立即下载持久化。HTTP 错误、业务 code 和 error object 保持失败语义，不包装成成功。

## 兼容边界

依据 https://docs.apimart.ai/cn 的各模型图片文档及 tasks/status。所有模型均以 JSON 提交 /v1/images/generations，不走 multipart edits。创建读取 data[0].task_id，查询读取 data.status 和 data.result.images[0].url 数组，保留全部成品图；异步失败读取 data.error.message。当前接入普通文生图/参考图编辑，不开放图层拆分、透明背景或官方兜底切换。Gemini 官方版无固定参考图张数上限，目录使用宿主上限 100；Ext 总参考图不得超过 60 MB，该合计限制仍由上游校验。

---

# ApiMart 异步视频 接口字段

## 协议身份

- 插件 ID：`apimart`。
- Provider ID：`apimart-video`。
- 能力：`video`。
- 默认 Base URL：`https://api.apimart.ai`。
- 鉴权驱动：`bearer`。
- 创建：`POST /v1/videos/generations`。
- 查询：`GET /v1/tasks/{{taskId}}`。

## 配置字段

| 字段 | 类型 | 必填 | 含义 |
| --- | --- | --- | --- |
| `apiKey` | secret | 是 | API Key |

## 统一字段映射

| 统一字段 | 类型 | 必填 | 上游映射 | 说明 |
| --- | --- | --- | --- | --- |
| `model` | string | 是 | `model` | ApiMart 上游模型 ID；Flash 使用 seedance-2-5-flash，Grok 使用 grok-imagine-1.5-video-ext。 |
| `prompt` | string | 是 | `prompt` | 视频提示词。 |
| `images` | media[] | 否 | `image_urls / image_with_roles` | 参考图使用 image_urls，首尾帧按显式角色发送 image_with_roles；两组不混用。 |
| `videos` | media[] | 否 | `video_urls` | 参考视频公网 URL，Muse 和 Grok 不支持。 |
| `audios` | media[] | 否 | `audio_urls` | 参考音频公网 URL，Muse 和 Grok 不支持。 |
| `duration` | integer | 否 | `duration` | 指定整数秒，按模型限定范围。 |
| `aspectRatio` | string | 否 | `size / aspect_ratio` | Seedance 2.5 首尾帧固定发送 adaptive。 |
| `resolution` | string | 否 | `resolution` | MiniMax/Wan 使用大写档位，其余小写；按模型限定取值。 |
| `generateAudio` | boolean | 否 | `generate_audio / audio` | MAGI/Seedance 发 generate_audio，Wan 发 audio；MiniMax/Muse 使用模型默认声音。 |
| `watermark` | boolean | 否 | `watermark` | 仅向支持模型发送；H3 Max 1080P 必须省略。 |

## 上游请求模板逐字段清单

下表由插件请求模板生成，覆盖 body、query、headers 和 multipart 文件声明中的每个字段。

| 上游位置 | 值或转换表达式 |
| --- | --- |
| `create.method` | `"POST"` |
| `create.path` | `"/v1/videos/generations"` |
| `create.contentType` | `"application/json"` |
| `create.body.model` | `{"$ref":"request.model"}` |
| `create.body.prompt` | `{"$ref":"request.prompt"}` |
| `create.body.duration` | `{"$coalesce":[{"$ref":"request.output.duration"},5]}` |
| `create.body.size` | `{"$omitEmpty":{"$if":{"condition":{"$or":[{"$in":[{"$ref":"request.model"},["seedance-2.0","seedance-2.5","seedance-2-5-flash"]]},{"$in":[{"$ref":"request.model"},["wan3.0-video"]]},{"$in":[{"$ref":"request.model"},["grok-imagine-1.5-video-ext"]]}]},"then":{"$if":{"condition":{"$and":[{"$in":[{"$ref":"request.model"},["seedance-2.5","seedance-2-5-flash"]]},{"$gt":[{"$len":{"$filter":{"from":{"$sortByOrder":{"$ref":"request.images"}},"as":"media","where":{"$in":[{"$ref":"media.role"},["first_frame","last_frame"]]}}}},0]}]},"then":"adaptive","else":{"$ref":"request.output.aspectRatio"}}},"else":null}}}` |
| `create.body.aspect_ratio` | `{"$omitEmpty":{"$if":{"condition":{"$or":[{"$in":[{"$ref":"request.model"},["magi-2"]]},{"$in":[{"$ref":"request.model"},["MiniMax-H3","MiniMax-H3-Max","MiniMax-H3-Lite"]]},{"$in":[{"$ref":"request.model"},["muse-video-ext"]]}]},"then":{"$if":{"condition":{"$in":[{"$ref":"request.output.aspectRatio"},["auto","adaptive"]]},"then":null,"else":{"$ref":"request.output.aspectRatio"}}},"else":null}}}` |
| `create.body.resolution` | `{"$omitEmpty":{"$if":{"condition":{"$or":[{"$in":[{"$ref":"request.model"},["MiniMax-H3","MiniMax-H3-Max","MiniMax-H3-Lite"]]},{"$in":[{"$ref":"request.model"},["wan3.0-video"]]}]},"then":{"$upper":{"$lower":{"$ref":"request.output.resolution"}}},"else":{"$lower":{"$ref":"request.output.resolution"}}}}}` |
| `create.body.image_urls` | `{"$omitEmpty":{"$map":{"from":{"$filter":{"from":{"$sortByOrder":{"$ref":"request.images"}},"as":"media","where":{"$in":[{"$coalesce":[{"$ref":"media.role"},"reference_image"]},["reference","reference_image"]]}}},"as":"media","in":{"$ref":"media.value"}}}}` |
| `create.body.image_with_roles` | `{"$omitEmpty":{"$map":{"from":{"$filter":{"from":{"$sortByOrder":{"$ref":"request.images"}},"as":"media","where":{"$in":[{"$ref":"media.role"},["first_frame","last_frame"]]}}},"as":"media","in":{"url":{"$ref":"media.value"},"role":{"$ref":"media.role"}}}}}` |
| `create.body.video_urls` | `{"$omitEmpty":{"$map":{"from":{"$sortByOrder":{"$ref":"request.videos"}},"as":"media","in":{"$ref":"media.value"}}}}` |
| `create.body.audio_urls` | `{"$omitEmpty":{"$map":{"from":{"$sortByOrder":{"$ref":"request.audios"}},"as":"media","in":{"$ref":"media.value"}}}}` |
| `create.body.omni_reference_task_type` | `{"$omitEmpty":{"$if":{"condition":{"$and":[{"$or":[{"$in":[{"$ref":"request.model"},["magi-2"]]},{"$in":[{"$ref":"request.model"},["seedance-2.5","seedance-2-5-flash"]]}]},{"$gt":[{"$add":[{"$len":{"$filter":{"from":{"$sortByOrder":{"$ref":"request.images"}},"as":"media","where":{"$in":[{"$coalesce":[{"$ref":"media.role"},"reference_image"]},["reference","reference_image"]]}}}},{"$len":{"$sortByOrder":{"$ref":"request.videos"}}},{"$len":{"$sortByOrder":{"$ref":"request.audios"}}}]},0]}]},"then":"reference","else":null}}}` |
| `create.body.generation_type` | `{"$omitEmpty":{"$if":{"condition":{"$and":[{"$in":[{"$ref":"request.model"},["wan3.0-video"]]},{"$gt":[{"$add":[{"$len":{"$filter":{"from":{"$sortByOrder":{"$ref":"request.images"}},"as":"media","where":{"$in":[{"$coalesce":[{"$ref":"media.role"},"reference_image"]},["reference","reference_image"]]}}}},{"$len":{"$sortByOrder":{"$ref":"request.videos"}}},{"$len":{"$sortByOrder":{"$ref":"request.audios"}}}]},0]}]},"then":"reference","else":null}}}` |
| `create.body.generate_audio` | `{"$omitEmpty":{"$if":{"condition":{"$or":[{"$in":[{"$ref":"request.model"},["magi-2"]]},{"$in":[{"$ref":"request.model"},["seedance-2.0","seedance-2.5","seedance-2-5-flash"]]}]},"then":{"$coalesce":[{"$ref":"request.output.generateAudio"},{"$ref":"request.generateAudio"}]},"else":null}}}` |
| `create.body.audio` | `{"$omitEmpty":{"$if":{"condition":{"$in":[{"$ref":"request.model"},["wan3.0-video"]]},"then":{"$coalesce":[{"$ref":"request.output.generateAudio"},{"$ref":"request.generateAudio"}]},"else":null}}}` |
| `create.body.watermark` | `{"$omitEmpty":{"$if":{"condition":{"$or":[{"$in":[{"$ref":"request.model"},["seedance-2.5","seedance-2-5-flash"]]},{"$in":[{"$ref":"request.model"},["wan3.0-video"]]},{"$and":[{"$in":[{"$ref":"request.model"},["MiniMax-H3","MiniMax-H3-Max","MiniMax-H3-Lite"]]},{"$not":{"$and":[{"$in":[{"$ref":"request.model"},["MiniMax-H3-Max"]]},{"$eq":[{"$lower":{"$ref":"request.output.resolution"}},"1080p"]}]}}]}]},"then":{"$coalesce":[{"$ref":"request.output.watermark"},{"$ref":"request.watermark"}]},"else":null}}}` |
| `poll.method` | `"GET"` |
| `poll.path` | `"/v1/tasks/{{taskId}}"` |
| `poll.query.language` | `"zh"` |
| `poll.intervalSeconds` | `5` |

## Provider 扩展键

- 无额外扩展键。

动态模型或工作流允许使用文档声明的完整 `parameters/input/extra_body` 对象；该对象是协议本身的开放 schema，不会被宿主裁剪。

## 响应映射逐字段清单

| 映射位置 | 上游路径或转换表达式 |
| --- | --- |
| `response.taskId` | `{"$coalesce":[{"$ref":"response.data.0.task_id"},{"$ref":"response.data.id"},{"$ref":"taskId"}]}` |
| `response.status` | `{"$if":{"condition":{"$ne":[{"$coalesce":[{"$ref":"response.code"},200]},200]},"then":"failed","else":{"$coalesce":[{"$ref":"response.data.status"},{"$ref":"response.data.0.status"},"pending"]}}}` |
| `response.message` | `{"$coalesce":[{"$ref":"response.data.error.message"},{"$ref":"response.error.message"},{"$ref":"response.message"}]}` |
| `response.errorPaths[0]` | `"error.code"` |
| `response.videos` | `{"$if":{"condition":{"$eq":[{"$ref":"response.data.status"},"completed"]},"then":{"$ref":"response.data.result.videos.0.url"},"else":null}}` |
| `response.usage` | `{"$ref":"response.data.usage"}` |
| `response.resultEphemeral` | `true` |

## 响应与错误

插件把上游 task/status/text/media/usage 映射为统一结果。临时媒体 URL 标记为 ephemeral，由宿主立即下载持久化。HTTP 错误、业务 code 和 error object 保持失败语义，不包装成成功。

## 兼容边界

依据 https://docs.apimart.ai/cn/api-reference/videos/ 各模型文档。仅开放文生视频、首尾帧和参考生成，Muse 仅文生/参考图，不将参考图伪装成首帧；不开放 edit/extend/draft。参考素材须为公网 URL，保留素材顺序。MAGI/Seedance 2.5 明确 reference 模式，Wan 明确 generation_type，防止图片被误判为首帧。返回 data[0].task_id 后使用统一任务查询；读取 data.result.videos[0].url 数组，临时作品交给宿主转存。官方文档与价格入口：https://docs.apimart.ai/cn/api-reference/tasks/status 、https://apimart.ai/pricing 。

<!-- YINGCE_MANIFEST_CONTRACT_START -->
## Manifest 完整接口定义

以下 JSON 与插件包内实际 `manifest.json` 逐字段一致，覆盖插件身份、权限、配置、鉴权、参数、校验、创建、Agent、查询、取消、结果下载、响应和 Agent 响应映射。`documentation` 字段的值就是当前完整文档；为避免文档在自身内部无限递归，JSON 中仅用等义占位文本表示正文。

```json
{
  "apiVersion": "yingce.plugin/v2",
  "id": "apimart",
  "name": "ApiMart 图片与视频",
  "version": "1.0.0",
  "author": "ApiMart / 影策",
  "description": "ApiMart 图片与视频 独立请求协议插件。",
  "documentation": "<当前插件的完整 documentation，由 README.md 与 docs/interface.md 拼接而成；为避免 JSON 递归，此处不重复展开正文。>",
  "permissions": [
    "generation.run",
    "media.read"
  ],
  "configuration": {
    "fields": [
      {
        "name": "apiKey",
        "type": "secret",
        "label": "API Key",
        "required": true
      }
    ]
  },
  "contributes": {
    "providers": [
      {
        "id": "apimart-image",
        "label": "ApiMart 异步图片",
        "capabilities": [
          "image"
        ],
        "scopes": [
          "admin.system-channel",
          "user.custom-channel",
          "canvas",
          "creation",
          "agent"
        ],
        "baseUrl": "https://api.apimart.ai",
        "requiresPublicMediaUrls": false,
        "auth": {
          "type": "bearer",
          "field": "apiKey"
        },
        "imageParameters": [
          {
            "name": "size",
            "label": "画幅比例",
            "type": "string",
            "binding": "aspectRatio",
            "encoding": "ratio",
            "pricing": true
          },
          {
            "name": "imageResolution",
            "label": "分辨率",
            "type": "string",
            "binding": "resolution",
            "pricing": true
          },
          {
            "name": "count",
            "label": "生成数量",
            "type": "integer",
            "binding": "imageCount",
            "min": 1,
            "max": 4,
            "step": 1,
            "default": 1
          }
        ],
        "parameters": [
          {
            "name": "model",
            "type": "string",
            "required": true,
            "mapping": "model",
            "description": "目录配置的 ApiMart 上游模型 ID。"
          },
          {
            "name": "prompt",
            "type": "string",
            "required": true,
            "mapping": "prompt",
            "description": "图片生成或编辑提示词。"
          },
          {
            "name": "images",
            "type": "media[]",
            "required": false,
            "mapping": "image_urls",
            "description": "按顺序发送参考图 URL 或 Data URI；不支持蒙版。"
          },
          {
            "name": "imageCount",
            "type": "integer",
            "required": false,
            "mapping": "n",
            "description": "Nano banana 2.1 官方版支持 1–4 张，其余模型仅 1 张。"
          },
          {
            "name": "aspectRatio",
            "type": "string",
            "required": false,
            "mapping": "size",
            "description": "宽高比；可用值由目录逐模型限定。"
          },
          {
            "name": "resolution",
            "type": "string",
            "required": false,
            "mapping": "resolution",
            "description": "独立分辨率档位，不映射到 quality。"
          },
          {
            "name": "providerOptions",
            "type": "object",
            "required": false,
            "mapping": "output_format",
            "description": "Seedream 可通过 apimart-image.output_format 选择 png 或 jpeg。"
          }
        ],
        "validations": [
          {
            "assert": {
              "$in": [
                {
                  "$ref": "request.model"
                },
                [
                  "gpt-image-2",
                  "seedream-5-5",
                  "seedream-5-0-pro",
                  "gemini-nano-banana-2.1",
                  "gemini-nano-banana-2.1-ext"
                ]
              ]
            },
            "message": "不支持的 ApiMart 图片模型。"
          },
          {
            "assert": {
              "$and": [
                {
                  "$gte": [
                    {
                      "$coalesce": [
                        {
                          "$ref": "request.output.count"
                        },
                        1
                      ]
                    },
                    1
                  ]
                },
                {
                  "$lte": [
                    {
                      "$coalesce": [
                        {
                          "$ref": "request.output.count"
                        },
                        1
                      ]
                    },
                    {
                      "$if": {
                        "condition": {
                          "$in": [
                            {
                              "$ref": "request.model"
                            },
                            [
                              "gemini-nano-banana-2.1"
                            ]
                          ]
                        },
                        "then": 4,
                        "else": 1
                      }
                    }
                  ]
                }
              ]
            },
            "message": "该 ApiMart 模型不支持此出图数量。"
          },
          {
            "assert": {
              "$lte": [
                {
                  "$len": {
                    "$sortByOrder": {
                      "$ref": "request.images"
                    }
                  }
                },
                {
                  "$if": {
                    "condition": {
                      "$in": [
                        {
                          "$ref": "request.model"
                        },
                        [
                          "seedream-5-5",
                          "seedream-5-0-pro"
                        ]
                      ]
                    },
                    "then": 10,
                    "else": {
                      "$if": {
                        "condition": {
                          "$in": [
                            {
                              "$ref": "request.model"
                            },
                            [
                              "gpt-image-2"
                            ]
                          ]
                        },
                        "then": 15,
                        "else": 100
                      }
                    }
                  }
                }
              ]
            },
            "message": "参考图数量超过模型上限。"
          },
          {
            "assert": {
              "$eq": [
                {
                  "$len": {
                    "$filter": {
                      "from": {
                        "$sortByOrder": {
                          "$ref": "request.images"
                        }
                      },
                      "as": "media",
                      "where": {
                        "$eq": [
                          {
                            "$ref": "media.role"
                          },
                          "mask"
                        ]
                      }
                    }
                  }
                },
                0
              ]
            },
            "message": "ApiMart 当前图片协议不支持蒙版。"
          },
          {
            "assert": {
              "$if": {
                "condition": {
                  "$ne": [
                    {
                      "$lower": {
                        "$ref": "request.output.resolution"
                      }
                    },
                    ""
                  ]
                },
                "then": {
                  "$in": [
                    {
                      "$lower": {
                        "$ref": "request.output.resolution"
                      }
                    },
                    {
                      "$if": {
                        "condition": {
                          "$in": [
                            {
                              "$ref": "request.model"
                            },
                            [
                              "seedream-5-5",
                              "seedream-5-0-pro"
                            ]
                          ]
                        },
                        "then": [
                          "1k",
                          "1.5k",
                          "2k"
                        ],
                        "else": [
                          "1k",
                          "2k",
                          "4k"
                        ]
                      }
                    }
                  ]
                },
                "else": true
              }
            },
            "message": "不支持的图片分辨率档位。"
          },
          {
            "assert": {
              "$if": {
                "condition": {
                  "$and": [
                    {
                      "$in": [
                        {
                          "$ref": "request.model"
                        },
                        [
                          "gemini-nano-banana-2.1-ext"
                        ]
                      ]
                    },
                    {
                      "$in": [
                        {
                          "$ref": "request.output.aspectRatio"
                        },
                        [
                          "1:4",
                          "4:1",
                          "1:8",
                          "8:1"
                        ]
                      ]
                    }
                  ]
                },
                "then": {
                  "$in": [
                    {
                      "$lower": {
                        "$ref": "request.output.resolution"
                      }
                    },
                    [
                      "",
                      "1k"
                    ]
                  ]
                },
                "else": true
              }
            },
            "message": "Nano banana 2.1 Ext 极端宽高比仅支持 1K。"
          }
        ],
        "create": {
          "method": "POST",
          "path": "/v1/images/generations",
          "contentType": "application/json",
          "body": {
            "model": {
              "$ref": "request.model"
            },
            "prompt": {
              "$ref": "request.prompt"
            },
            "n": {
              "$coalesce": [
                {
                  "$ref": "request.output.count"
                },
                1
              ]
            },
            "size": {
              "$omitEmpty": {
                "$ref": "request.output.aspectRatio"
              }
            },
            "resolution": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$in": [
                      {
                        "$ref": "request.model"
                      },
                      [
                        "gpt-image-2"
                      ]
                    ]
                  },
                  "then": {
                    "$lower": {
                      "$ref": "request.output.resolution"
                    }
                  },
                  "else": {
                    "$upper": {
                      "$lower": {
                        "$ref": "request.output.resolution"
                      }
                    }
                  }
                }
              }
            },
            "image_urls": {
              "$omitEmpty": {
                "$map": {
                  "from": {
                    "$sortByOrder": {
                      "$ref": "request.images"
                    }
                  },
                  "as": "media",
                  "in": {
                    "$ref": "media.value"
                  }
                }
              }
            },
            "output_format": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$in": [
                      {
                        "$ref": "request.model"
                      },
                      [
                        "seedream-5-5",
                        "seedream-5-0-pro"
                      ]
                    ]
                  },
                  "then": {
                    "$ref": "request.providerOptions.apimart-image.output_format"
                  },
                  "else": null
                }
              }
            }
          }
        },
        "poll": {
          "method": "GET",
          "path": "/v1/tasks/{{taskId}}",
          "query": {
            "language": "zh"
          }
        },
        "response": {
          "taskId": {
            "$coalesce": [
              {
                "$ref": "response.data.0.task_id"
              },
              {
                "$ref": "response.data.id"
              },
              {
                "$ref": "taskId"
              }
            ]
          },
          "status": {
            "$if": {
              "condition": {
                "$ne": [
                  {
                    "$coalesce": [
                      {
                        "$ref": "response.code"
                      },
                      200
                    ]
                  },
                  200
                ]
              },
              "then": "failed",
              "else": {
                "$coalesce": [
                  {
                    "$ref": "response.data.status"
                  },
                  {
                    "$ref": "response.data.0.status"
                  },
                  "pending"
                ]
              }
            }
          },
          "message": {
            "$coalesce": [
              {
                "$ref": "response.data.error.message"
              },
              {
                "$ref": "response.error.message"
              },
              {
                "$ref": "response.message"
              }
            ]
          },
          "errorPaths": [
            "error.code"
          ],
          "images": {
            "$if": {
              "condition": {
                "$eq": [
                  {
                    "$ref": "response.data.status"
                  },
                  "completed"
                ]
              },
              "then": {
                "$ref": "response.data.result.images.0.url"
              },
              "else": null
            }
          },
          "usage": {
            "$ref": "response.data.usage"
          },
          "resultEphemeral": true
        }
      },
      {
        "id": "apimart-video",
        "label": "ApiMart 异步视频",
        "capabilities": [
          "video"
        ],
        "scopes": [
          "admin.system-channel",
          "user.custom-channel",
          "canvas",
          "creation",
          "agent"
        ],
        "baseUrl": "https://api.apimart.ai",
        "requiresPublicMediaUrls": true,
        "auth": {
          "type": "bearer",
          "field": "apiKey"
        },
        "videoReferences": {
          "layout": "image-urls",
          "token": "图片{n}",
          "dramaTailFrame": "reference-image"
        },
        "parameters": [
          {
            "name": "model",
            "type": "string",
            "required": true,
            "mapping": "model",
            "description": "ApiMart 上游模型 ID；Flash 使用 seedance-2-5-flash，Grok 使用 grok-imagine-1.5-video-ext。"
          },
          {
            "name": "prompt",
            "type": "string",
            "required": true,
            "mapping": "prompt",
            "description": "视频提示词。"
          },
          {
            "name": "images",
            "type": "media[]",
            "required": false,
            "mapping": "image_urls / image_with_roles",
            "description": "参考图使用 image_urls，首尾帧按显式角色发送 image_with_roles；两组不混用。"
          },
          {
            "name": "videos",
            "type": "media[]",
            "required": false,
            "mapping": "video_urls",
            "description": "参考视频公网 URL，Muse 和 Grok 不支持。"
          },
          {
            "name": "audios",
            "type": "media[]",
            "required": false,
            "mapping": "audio_urls",
            "description": "参考音频公网 URL，Muse 和 Grok 不支持。"
          },
          {
            "name": "duration",
            "type": "integer",
            "required": false,
            "mapping": "duration",
            "description": "指定整数秒，按模型限定范围。"
          },
          {
            "name": "aspectRatio",
            "type": "string",
            "required": false,
            "mapping": "size / aspect_ratio",
            "description": "Seedance 2.5 首尾帧固定发送 adaptive。"
          },
          {
            "name": "resolution",
            "type": "string",
            "required": false,
            "mapping": "resolution",
            "description": "MiniMax/Wan 使用大写档位，其余小写；按模型限定取值。"
          },
          {
            "name": "generateAudio",
            "type": "boolean",
            "required": false,
            "mapping": "generate_audio / audio",
            "description": "MAGI/Seedance 发 generate_audio，Wan 发 audio；MiniMax/Muse 使用模型默认声音。"
          },
          {
            "name": "watermark",
            "type": "boolean",
            "required": false,
            "mapping": "watermark",
            "description": "仅向支持模型发送；H3 Max 1080P 必须省略。"
          }
        ],
        "validations": [
          {
            "assert": {
              "$in": [
                {
                  "$ref": "request.model"
                },
                [
                  "magi-2",
                  "seedance-2.5",
                  "seedance-2-5-flash",
                  "seedance-2.0",
                  "MiniMax-H3",
                  "MiniMax-H3-Max",
                  "MiniMax-H3-Lite",
                  "wan3.0-video",
                  "muse-video-ext",
                  "grok-imagine-1.5-video-ext"
                ]
              ]
            },
            "message": "不支持的 ApiMart 视频模型。"
          },
          {
            "assert": {
              "$and": [
                {
                  "$gte": [
                    {
                      "$coalesce": [
                        {
                          "$ref": "request.output.duration"
                        },
                        5
                      ]
                    },
                    {
                      "$if": {
                        "condition": {
                          "$in": [
                            {
                              "$ref": "request.model"
                            },
                            [
                              "grok-imagine-1.5-video-ext"
                            ]
                          ]
                        },
                        "then": 1,
                        "else": {
                          "$if": {
                            "condition": {
                              "$or": [
                                {
                                  "$in": [
                                    {
                                      "$ref": "request.model"
                                    },
                                    [
                                      "wan3.0-video"
                                    ]
                                  ]
                                },
                                {
                                  "$in": [
                                    {
                                      "$ref": "request.model"
                                    },
                                    [
                                      "muse-video-ext"
                                    ]
                                  ]
                                }
                              ]
                            },
                            "then": 2,
                            "else": {
                              "$if": {
                                "condition": {
                                  "$in": [
                                    {
                                      "$ref": "request.model"
                                    },
                                    [
                                      "MiniMax-H3-Max"
                                    ]
                                  ]
                                },
                                "then": 5,
                                "else": 4
                              }
                            }
                          }
                        }
                      }
                    }
                  ]
                },
                {
                  "$lte": [
                    {
                      "$coalesce": [
                        {
                          "$ref": "request.output.duration"
                        },
                        5
                      ]
                    },
                    {
                      "$if": {
                        "condition": {
                          "$or": [
                            {
                              "$in": [
                                {
                                  "$ref": "request.model"
                                },
                                [
                                  "magi-2"
                                ]
                              ]
                            },
                            {
                              "$in": [
                                {
                                  "$ref": "request.model"
                                },
                                [
                                  "seedance-2.5",
                                  "seedance-2-5-flash"
                                ]
                              ]
                            },
                            {
                              "$in": [
                                {
                                  "$ref": "request.model"
                                },
                                [
                                  "wan3.0-video"
                                ]
                              ]
                            }
                          ]
                        },
                        "then": 30,
                        "else": {
                          "$if": {
                            "condition": {
                              "$in": [
                                {
                                  "$ref": "request.model"
                                },
                                [
                                  "muse-video-ext"
                                ]
                              ]
                            },
                            "then": 10,
                            "else": 15
                          }
                        }
                      }
                    }
                  ]
                }
              ]
            },
            "message": "视频时长超出模型范围。"
          },
          {
            "assert": {
              "$if": {
                "condition": {
                  "$ne": [
                    {
                      "$lower": {
                        "$ref": "request.output.resolution"
                      }
                    },
                    ""
                  ]
                },
                "then": {
                  "$in": [
                    {
                      "$lower": {
                        "$ref": "request.output.resolution"
                      }
                    },
                    {
                      "$if": {
                        "condition": {
                          "$in": [
                            {
                              "$ref": "request.model"
                            },
                            [
                              "magi-2"
                            ]
                          ]
                        },
                        "then": [
                          "1080p"
                        ],
                        "else": {
                          "$if": {
                            "condition": {
                              "$in": [
                                {
                                  "$ref": "request.model"
                                },
                                [
                                  "muse-video-ext"
                                ]
                              ]
                            },
                            "then": [
                              "720p"
                            ],
                            "else": {
                              "$if": {
                                "condition": {
                                  "$in": [
                                    {
                                      "$ref": "request.model"
                                    },
                                    [
                                      "MiniMax-H3"
                                    ]
                                  ]
                                },
                                "then": [
                                  "768p",
                                  "2k"
                                ],
                                "else": {
                                  "$if": {
                                    "condition": {
                                      "$in": [
                                        {
                                          "$ref": "request.model"
                                        },
                                        [
                                          "MiniMax-H3-Max"
                                        ]
                                      ]
                                    },
                                    "then": [
                                      "480p",
                                      "768p",
                                      "1080p"
                                    ],
                                    "else": {
                                      "$if": {
                                        "condition": {
                                          "$in": [
                                            {
                                              "$ref": "request.model"
                                            },
                                            [
                                              "MiniMax-H3-Lite"
                                            ]
                                          ]
                                        },
                                        "then": [
                                          "480p",
                                          "768p"
                                        ],
                                        "else": {
                                          "$if": {
                                            "condition": {
                                              "$in": [
                                                {
                                                  "$ref": "request.model"
                                                },
                                                [
                                                  "seedance-2.5",
                                                  "seedance-2-5-flash"
                                                ]
                                              ]
                                            },
                                            "then": {
                                              "$if": {
                                                "condition": {
                                                  "$in": [
                                                    {
                                                      "$ref": "request.model"
                                                    },
                                                    [
                                                      "seedance-2-5-flash"
                                                    ]
                                                  ]
                                                },
                                                "then": [
                                                  "480p",
                                                  "720p"
                                                ],
                                                "else": [
                                                  "480p",
                                                  "720p",
                                                  "1080p",
                                                  "4k"
                                                ]
                                              }
                                            },
                                            "else": {
                                              "$if": {
                                                "condition": {
                                                  "$in": [
                                                    {
                                                      "$ref": "request.model"
                                                    },
                                                    [
                                                      "seedance-2.0"
                                                    ]
                                                  ]
                                                },
                                                "then": [
                                                  "480p",
                                                  "720p",
                                                  "1080p",
                                                  "4k"
                                                ],
                                                "else": [
                                                  "480p",
                                                  "720p",
                                                  "1080p"
                                                ]
                                              }
                                            }
                                          }
                                        }
                                      }
                                    }
                                  }
                                }
                              }
                            }
                          }
                        }
                      }
                    }
                  ]
                },
                "else": true
              }
            },
            "message": "不支持的 ApiMart 视频分辨率。"
          },
          {
            "assert": {
              "$lte": [
                {
                  "$len": {
                    "$filter": {
                      "from": {
                        "$sortByOrder": {
                          "$ref": "request.images"
                        }
                      },
                      "as": "media",
                      "where": {
                        "$in": [
                          {
                            "$coalesce": [
                              {
                                "$ref": "media.role"
                              },
                              "reference_image"
                            ]
                          },
                          [
                            "reference",
                            "reference_image"
                          ]
                        ]
                      }
                    }
                  }
                },
                {
                  "$if": {
                    "condition": {
                      "$in": [
                        {
                          "$ref": "request.model"
                        },
                        [
                          "seedance-2.5"
                        ]
                      ]
                    },
                    "then": 30,
                    "else": {
                      "$if": {
                        "condition": {
                          "$in": [
                            {
                              "$ref": "request.model"
                            },
                            [
                              "grok-imagine-1.5-video-ext"
                            ]
                          ]
                        },
                        "then": 14,
                        "else": {
                          "$if": {
                            "condition": {
                              "$or": [
                                {
                                  "$in": [
                                    {
                                      "$ref": "request.model"
                                    },
                                    [
                                      "magi-2"
                                    ]
                                  ]
                                },
                                {
                                  "$in": [
                                    {
                                      "$ref": "request.model"
                                    },
                                    [
                                      "wan3.0-video"
                                    ]
                                  ]
                                },
                                {
                                  "$in": [
                                    {
                                      "$ref": "request.model"
                                    },
                                    [
                                      "seedance-2-5-flash"
                                    ]
                                  ]
                                }
                              ]
                            },
                            "then": 10,
                            "else": 9
                          }
                        }
                      }
                    }
                  }
                }
              ]
            },
            "message": "参考图数量超过模型上限。"
          },
          {
            "assert": {
              "$and": [
                {
                  "$lte": [
                    {
                      "$len": {
                        "$sortByOrder": {
                          "$ref": "request.videos"
                        }
                      }
                    },
                    {
                      "$if": {
                        "condition": {
                          "$in": [
                            {
                              "$ref": "request.model"
                            },
                            [
                              "seedance-2.5"
                            ]
                          ]
                        },
                        "then": 10,
                        "else": {
                          "$if": {
                            "condition": {
                              "$or": [
                                {
                                  "$in": [
                                    {
                                      "$ref": "request.model"
                                    },
                                    [
                                      "magi-2"
                                    ]
                                  ]
                                },
                                {
                                  "$in": [
                                    {
                                      "$ref": "request.model"
                                    },
                                    [
                                      "wan3.0-video"
                                    ]
                                  ]
                                },
                                {
                                  "$in": [
                                    {
                                      "$ref": "request.model"
                                    },
                                    [
                                      "seedance-2-5-flash"
                                    ]
                                  ]
                                }
                              ]
                            },
                            "then": 5,
                            "else": {
                              "$if": {
                                "condition": {
                                  "$or": [
                                    {
                                      "$in": [
                                        {
                                          "$ref": "request.model"
                                        },
                                        [
                                          "grok-imagine-1.5-video-ext"
                                        ]
                                      ]
                                    },
                                    {
                                      "$in": [
                                        {
                                          "$ref": "request.model"
                                        },
                                        [
                                          "muse-video-ext"
                                        ]
                                      ]
                                    }
                                  ]
                                },
                                "then": 0,
                                "else": 3
                              }
                            }
                          }
                        }
                      }
                    }
                  ]
                },
                {
                  "$lte": [
                    {
                      "$len": {
                        "$sortByOrder": {
                          "$ref": "request.audios"
                        }
                      }
                    },
                    {
                      "$if": {
                        "condition": {
                          "$in": [
                            {
                              "$ref": "request.model"
                            },
                            [
                              "seedance-2.5"
                            ]
                          ]
                        },
                        "then": 10,
                        "else": {
                          "$if": {
                            "condition": {
                              "$or": [
                                {
                                  "$in": [
                                    {
                                      "$ref": "request.model"
                                    },
                                    [
                                      "magi-2"
                                    ]
                                  ]
                                },
                                {
                                  "$in": [
                                    {
                                      "$ref": "request.model"
                                    },
                                    [
                                      "wan3.0-video"
                                    ]
                                  ]
                                },
                                {
                                  "$in": [
                                    {
                                      "$ref": "request.model"
                                    },
                                    [
                                      "seedance-2-5-flash"
                                    ]
                                  ]
                                }
                              ]
                            },
                            "then": 5,
                            "else": {
                              "$if": {
                                "condition": {
                                  "$or": [
                                    {
                                      "$in": [
                                        {
                                          "$ref": "request.model"
                                        },
                                        [
                                          "grok-imagine-1.5-video-ext"
                                        ]
                                      ]
                                    },
                                    {
                                      "$in": [
                                        {
                                          "$ref": "request.model"
                                        },
                                        [
                                          "muse-video-ext"
                                        ]
                                      ]
                                    }
                                  ]
                                },
                                "then": 0,
                                "else": 3
                              }
                            }
                          }
                        }
                      }
                    }
                  ]
                }
              ]
            },
            "message": "参考视频或音频数量超过模型上限。"
          },
          {
            "assert": {
              "$eq": [
                {
                  "$add": [
                    {
                      "$len": {
                        "$filter": {
                          "from": {
                            "$sortByOrder": {
                              "$ref": "request.images"
                            }
                          },
                          "as": "media",
                          "where": {
                            "$in": [
                              {
                                "$ref": "media.role"
                              },
                              [
                                "first_frame",
                                "last_frame"
                              ]
                            ]
                          }
                        }
                      }
                    },
                    {
                      "$len": {
                        "$filter": {
                          "from": {
                            "$sortByOrder": {
                              "$ref": "request.images"
                            }
                          },
                          "as": "media",
                          "where": {
                            "$in": [
                              {
                                "$coalesce": [
                                  {
                                    "$ref": "media.role"
                                  },
                                  "reference_image"
                                ]
                              },
                              [
                                "reference",
                                "reference_image"
                              ]
                            ]
                          }
                        }
                      }
                    }
                  ]
                },
                {
                  "$len": {
                    "$sortByOrder": {
                      "$ref": "request.images"
                    }
                  }
                }
              ]
            },
            "message": "不支持的图片角色。"
          },
          {
            "assert": {
              "$if": {
                "condition": {
                  "$gt": [
                    {
                      "$len": {
                        "$filter": {
                          "from": {
                            "$sortByOrder": {
                              "$ref": "request.images"
                            }
                          },
                          "as": "media",
                          "where": {
                            "$in": [
                              {
                                "$ref": "media.role"
                              },
                              [
                                "first_frame",
                                "last_frame"
                              ]
                            ]
                          }
                        }
                      }
                    },
                    0
                  ]
                },
                "then": {
                  "$eq": [
                    {
                      "$gt": [
                        {
                          "$add": [
                            {
                              "$len": {
                                "$filter": {
                                  "from": {
                                    "$sortByOrder": {
                                      "$ref": "request.images"
                                    }
                                  },
                                  "as": "media",
                                  "where": {
                                    "$in": [
                                      {
                                        "$coalesce": [
                                          {
                                            "$ref": "media.role"
                                          },
                                          "reference_image"
                                        ]
                                      },
                                      [
                                        "reference",
                                        "reference_image"
                                      ]
                                    ]
                                  }
                                }
                              }
                            },
                            {
                              "$len": {
                                "$sortByOrder": {
                                  "$ref": "request.videos"
                                }
                              }
                            },
                            {
                              "$len": {
                                "$sortByOrder": {
                                  "$ref": "request.audios"
                                }
                              }
                            }
                          ]
                        },
                        0
                      ]
                    },
                    false
                  ]
                },
                "else": true
              }
            },
            "message": "首尾帧与参考素材请分开提交。"
          },
          {
            "assert": {
              "$lte": [
                {
                  "$len": {
                    "$filter": {
                      "from": {
                        "$filter": {
                          "from": {
                            "$sortByOrder": {
                              "$ref": "request.images"
                            }
                          },
                          "as": "media",
                          "where": {
                            "$in": [
                              {
                                "$ref": "media.role"
                              },
                              [
                                "first_frame",
                                "last_frame"
                              ]
                            ]
                          }
                        }
                      },
                      "as": "media",
                      "where": {
                        "$eq": [
                          {
                            "$ref": "media.role"
                          },
                          "first_frame"
                        ]
                      }
                    }
                  }
                },
                1
              ]
            },
            "message": "首帧和尾帧各最多一张。"
          },
          {
            "assert": {
              "$lte": [
                {
                  "$len": {
                    "$filter": {
                      "from": {
                        "$filter": {
                          "from": {
                            "$sortByOrder": {
                              "$ref": "request.images"
                            }
                          },
                          "as": "media",
                          "where": {
                            "$in": [
                              {
                                "$ref": "media.role"
                              },
                              [
                                "first_frame",
                                "last_frame"
                              ]
                            ]
                          }
                        }
                      },
                      "as": "media",
                      "where": {
                        "$eq": [
                          {
                            "$ref": "media.role"
                          },
                          "last_frame"
                        ]
                      }
                    }
                  }
                },
                1
              ]
            },
            "message": "首帧和尾帧各最多一张。"
          },
          {
            "assert": {
              "$if": {
                "condition": {
                  "$gt": [
                    {
                      "$len": {
                        "$filter": {
                          "from": {
                            "$filter": {
                              "from": {
                                "$sortByOrder": {
                                  "$ref": "request.images"
                                }
                              },
                              "as": "media",
                              "where": {
                                "$in": [
                                  {
                                    "$ref": "media.role"
                                  },
                                  [
                                    "first_frame",
                                    "last_frame"
                                  ]
                                ]
                              }
                            }
                          },
                          "as": "media",
                          "where": {
                            "$eq": [
                              {
                                "$ref": "media.role"
                              },
                              "last_frame"
                            ]
                          }
                        }
                      }
                    },
                    0
                  ]
                },
                "then": {
                  "$gt": [
                    {
                      "$len": {
                        "$filter": {
                          "from": {
                            "$filter": {
                              "from": {
                                "$sortByOrder": {
                                  "$ref": "request.images"
                                }
                              },
                              "as": "media",
                              "where": {
                                "$in": [
                                  {
                                    "$ref": "media.role"
                                  },
                                  [
                                    "first_frame",
                                    "last_frame"
                                  ]
                                ]
                              }
                            }
                          },
                          "as": "media",
                          "where": {
                            "$eq": [
                              {
                                "$ref": "media.role"
                              },
                              "first_frame"
                            ]
                          }
                        }
                      }
                    },
                    0
                  ]
                },
                "else": true
              }
            },
            "message": "尾帧必须搭配首帧。"
          },
          {
            "assert": {
              "$if": {
                "condition": {
                  "$in": [
                    {
                      "$ref": "request.model"
                    },
                    [
                      "muse-video-ext"
                    ]
                  ]
                },
                "then": {
                  "$eq": [
                    {
                      "$gt": [
                        {
                          "$len": {
                            "$filter": {
                              "from": {
                                "$sortByOrder": {
                                  "$ref": "request.images"
                                }
                              },
                              "as": "media",
                              "where": {
                                "$in": [
                                  {
                                    "$ref": "media.role"
                                  },
                                  [
                                    "first_frame",
                                    "last_frame"
                                  ]
                                ]
                              }
                            }
                          }
                        },
                        0
                      ]
                    },
                    false
                  ]
                },
                "else": true
              }
            },
            "message": "Muse 仅支持参考图，不支持首尾帧控制。"
          },
          {
            "assert": {
              "$if": {
                "condition": {
                  "$and": [
                    {
                      "$in": [
                        {
                          "$ref": "request.model"
                        },
                        [
                          "grok-imagine-1.5-video-ext"
                        ]
                      ]
                    },
                    {
                      "$eq": [
                        {
                          "$lower": {
                            "$ref": "request.output.resolution"
                          }
                        },
                        "1080p"
                      ]
                    }
                  ]
                },
                "then": {
                  "$and": [
                    {
                      "$eq": [
                        {
                          "$len": {
                            "$filter": {
                              "from": {
                                "$sortByOrder": {
                                  "$ref": "request.images"
                                }
                              },
                              "as": "media",
                              "where": {
                                "$in": [
                                  {
                                    "$coalesce": [
                                      {
                                        "$ref": "media.role"
                                      },
                                      "reference_image"
                                    ]
                                  },
                                  [
                                    "reference",
                                    "reference_image"
                                  ]
                                ]
                              }
                            }
                          }
                        },
                        0
                      ]
                    },
                    {
                      "$eq": [
                        {
                          "$len": {
                            "$filter": {
                              "from": {
                                "$filter": {
                                  "from": {
                                    "$sortByOrder": {
                                      "$ref": "request.images"
                                    }
                                  },
                                  "as": "media",
                                  "where": {
                                    "$in": [
                                      {
                                        "$ref": "media.role"
                                      },
                                      [
                                        "first_frame",
                                        "last_frame"
                                      ]
                                    ]
                                  }
                                }
                              },
                              "as": "media",
                              "where": {
                                "$eq": [
                                  {
                                    "$ref": "media.role"
                                  },
                                  "last_frame"
                                ]
                              }
                            }
                          }
                        },
                        0
                      ]
                    }
                  ]
                },
                "else": true
              }
            },
            "message": "Grok 1080P 只支持文生或仅首帧。"
          },
          {
            "assert": {
              "$if": {
                "condition": {
                  "$and": [
                    {
                      "$in": [
                        {
                          "$ref": "request.model"
                        },
                        [
                          "magi-2"
                        ]
                      ]
                    },
                    {
                      "$gt": [
                        {
                          "$len": {
                            "$filter": {
                              "from": {
                                "$sortByOrder": {
                                  "$ref": "request.images"
                                }
                              },
                              "as": "media",
                              "where": {
                                "$in": [
                                  {
                                    "$ref": "media.role"
                                  },
                                  [
                                    "first_frame",
                                    "last_frame"
                                  ]
                                ]
                              }
                            }
                          }
                        },
                        0
                      ]
                    }
                  ]
                },
                "then": {
                  "$ne": [
                    {
                      "$ref": "request.output.aspectRatio"
                    },
                    "21:9"
                  ]
                },
                "else": true
              }
            },
            "message": "MAGI 首尾帧不支持 21:9。"
          },
          {
            "assert": {
              "$if": {
                "condition": {
                  "$and": [
                    {
                      "$or": [
                        {
                          "$in": [
                            {
                              "$ref": "request.model"
                            },
                            [
                              "MiniMax-H3",
                              "MiniMax-H3-Max",
                              "MiniMax-H3-Lite"
                            ]
                          ]
                        },
                        {
                          "$in": [
                            {
                              "$ref": "request.model"
                            },
                            [
                              "seedance-2.0"
                            ]
                          ]
                        }
                      ]
                    },
                    {
                      "$gt": [
                        {
                          "$len": {
                            "$sortByOrder": {
                              "$ref": "request.audios"
                            }
                          }
                        },
                        0
                      ]
                    }
                  ]
                },
                "then": {
                  "$gt": [
                    {
                      "$add": [
                        {
                          "$len": {
                            "$filter": {
                              "from": {
                                "$sortByOrder": {
                                  "$ref": "request.images"
                                }
                              },
                              "as": "media",
                              "where": {
                                "$in": [
                                  {
                                    "$coalesce": [
                                      {
                                        "$ref": "media.role"
                                      },
                                      "reference_image"
                                    ]
                                  },
                                  [
                                    "reference",
                                    "reference_image"
                                  ]
                                ]
                              }
                            }
                          }
                        },
                        {
                          "$len": {
                            "$sortByOrder": {
                              "$ref": "request.videos"
                            }
                          }
                        }
                      ]
                    },
                    0
                  ]
                },
                "else": true
              }
            },
            "message": "参考音频需要搭配参考图或视频。"
          },
          {
            "assert": {
              "$if": {
                "condition": {
                  "$and": [
                    {
                      "$in": [
                        {
                          "$ref": "request.model"
                        },
                        [
                          "MiniMax-H3-Lite"
                        ]
                      ]
                    },
                    {
                      "$eq": [
                        {
                          "$gt": [
                            {
                              "$len": {
                                "$filter": {
                                  "from": {
                                    "$sortByOrder": {
                                      "$ref": "request.images"
                                    }
                                  },
                                  "as": "media",
                                  "where": {
                                    "$in": [
                                      {
                                        "$ref": "media.role"
                                      },
                                      [
                                        "first_frame",
                                        "last_frame"
                                      ]
                                    ]
                                  }
                                }
                              }
                            },
                            0
                          ]
                        },
                        false
                      ]
                    }
                  ]
                },
                "then": {
                  "$not": {
                    "$in": [
                      {
                        "$ref": "request.output.aspectRatio"
                      },
                      [
                        "auto",
                        "adaptive"
                      ]
                    ]
                  }
                },
                "else": true
              }
            },
            "message": "H3 Lite 文生和参考模式需要具体比例。"
          }
        ],
        "create": {
          "method": "POST",
          "path": "/v1/videos/generations",
          "contentType": "application/json",
          "body": {
            "model": {
              "$ref": "request.model"
            },
            "prompt": {
              "$ref": "request.prompt"
            },
            "duration": {
              "$coalesce": [
                {
                  "$ref": "request.output.duration"
                },
                5
              ]
            },
            "size": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$or": [
                      {
                        "$in": [
                          {
                            "$ref": "request.model"
                          },
                          [
                            "seedance-2.0",
                            "seedance-2.5",
                            "seedance-2-5-flash"
                          ]
                        ]
                      },
                      {
                        "$in": [
                          {
                            "$ref": "request.model"
                          },
                          [
                            "wan3.0-video"
                          ]
                        ]
                      },
                      {
                        "$in": [
                          {
                            "$ref": "request.model"
                          },
                          [
                            "grok-imagine-1.5-video-ext"
                          ]
                        ]
                      }
                    ]
                  },
                  "then": {
                    "$if": {
                      "condition": {
                        "$and": [
                          {
                            "$in": [
                              {
                                "$ref": "request.model"
                              },
                              [
                                "seedance-2.5",
                                "seedance-2-5-flash"
                              ]
                            ]
                          },
                          {
                            "$gt": [
                              {
                                "$len": {
                                  "$filter": {
                                    "from": {
                                      "$sortByOrder": {
                                        "$ref": "request.images"
                                      }
                                    },
                                    "as": "media",
                                    "where": {
                                      "$in": [
                                        {
                                          "$ref": "media.role"
                                        },
                                        [
                                          "first_frame",
                                          "last_frame"
                                        ]
                                      ]
                                    }
                                  }
                                }
                              },
                              0
                            ]
                          }
                        ]
                      },
                      "then": "adaptive",
                      "else": {
                        "$ref": "request.output.aspectRatio"
                      }
                    }
                  },
                  "else": null
                }
              }
            },
            "aspect_ratio": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$or": [
                      {
                        "$in": [
                          {
                            "$ref": "request.model"
                          },
                          [
                            "magi-2"
                          ]
                        ]
                      },
                      {
                        "$in": [
                          {
                            "$ref": "request.model"
                          },
                          [
                            "MiniMax-H3",
                            "MiniMax-H3-Max",
                            "MiniMax-H3-Lite"
                          ]
                        ]
                      },
                      {
                        "$in": [
                          {
                            "$ref": "request.model"
                          },
                          [
                            "muse-video-ext"
                          ]
                        ]
                      }
                    ]
                  },
                  "then": {
                    "$if": {
                      "condition": {
                        "$in": [
                          {
                            "$ref": "request.output.aspectRatio"
                          },
                          [
                            "auto",
                            "adaptive"
                          ]
                        ]
                      },
                      "then": null,
                      "else": {
                        "$ref": "request.output.aspectRatio"
                      }
                    }
                  },
                  "else": null
                }
              }
            },
            "resolution": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$or": [
                      {
                        "$in": [
                          {
                            "$ref": "request.model"
                          },
                          [
                            "MiniMax-H3",
                            "MiniMax-H3-Max",
                            "MiniMax-H3-Lite"
                          ]
                        ]
                      },
                      {
                        "$in": [
                          {
                            "$ref": "request.model"
                          },
                          [
                            "wan3.0-video"
                          ]
                        ]
                      }
                    ]
                  },
                  "then": {
                    "$upper": {
                      "$lower": {
                        "$ref": "request.output.resolution"
                      }
                    }
                  },
                  "else": {
                    "$lower": {
                      "$ref": "request.output.resolution"
                    }
                  }
                }
              }
            },
            "image_urls": {
              "$omitEmpty": {
                "$map": {
                  "from": {
                    "$filter": {
                      "from": {
                        "$sortByOrder": {
                          "$ref": "request.images"
                        }
                      },
                      "as": "media",
                      "where": {
                        "$in": [
                          {
                            "$coalesce": [
                              {
                                "$ref": "media.role"
                              },
                              "reference_image"
                            ]
                          },
                          [
                            "reference",
                            "reference_image"
                          ]
                        ]
                      }
                    }
                  },
                  "as": "media",
                  "in": {
                    "$ref": "media.value"
                  }
                }
              }
            },
            "image_with_roles": {
              "$omitEmpty": {
                "$map": {
                  "from": {
                    "$filter": {
                      "from": {
                        "$sortByOrder": {
                          "$ref": "request.images"
                        }
                      },
                      "as": "media",
                      "where": {
                        "$in": [
                          {
                            "$ref": "media.role"
                          },
                          [
                            "first_frame",
                            "last_frame"
                          ]
                        ]
                      }
                    }
                  },
                  "as": "media",
                  "in": {
                    "url": {
                      "$ref": "media.value"
                    },
                    "role": {
                      "$ref": "media.role"
                    }
                  }
                }
              }
            },
            "video_urls": {
              "$omitEmpty": {
                "$map": {
                  "from": {
                    "$sortByOrder": {
                      "$ref": "request.videos"
                    }
                  },
                  "as": "media",
                  "in": {
                    "$ref": "media.value"
                  }
                }
              }
            },
            "audio_urls": {
              "$omitEmpty": {
                "$map": {
                  "from": {
                    "$sortByOrder": {
                      "$ref": "request.audios"
                    }
                  },
                  "as": "media",
                  "in": {
                    "$ref": "media.value"
                  }
                }
              }
            },
            "omni_reference_task_type": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$and": [
                      {
                        "$or": [
                          {
                            "$in": [
                              {
                                "$ref": "request.model"
                              },
                              [
                                "magi-2"
                              ]
                            ]
                          },
                          {
                            "$in": [
                              {
                                "$ref": "request.model"
                              },
                              [
                                "seedance-2.5",
                                "seedance-2-5-flash"
                              ]
                            ]
                          }
                        ]
                      },
                      {
                        "$gt": [
                          {
                            "$add": [
                              {
                                "$len": {
                                  "$filter": {
                                    "from": {
                                      "$sortByOrder": {
                                        "$ref": "request.images"
                                      }
                                    },
                                    "as": "media",
                                    "where": {
                                      "$in": [
                                        {
                                          "$coalesce": [
                                            {
                                              "$ref": "media.role"
                                            },
                                            "reference_image"
                                          ]
                                        },
                                        [
                                          "reference",
                                          "reference_image"
                                        ]
                                      ]
                                    }
                                  }
                                }
                              },
                              {
                                "$len": {
                                  "$sortByOrder": {
                                    "$ref": "request.videos"
                                  }
                                }
                              },
                              {
                                "$len": {
                                  "$sortByOrder": {
                                    "$ref": "request.audios"
                                  }
                                }
                              }
                            ]
                          },
                          0
                        ]
                      }
                    ]
                  },
                  "then": "reference",
                  "else": null
                }
              }
            },
            "generation_type": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$and": [
                      {
                        "$in": [
                          {
                            "$ref": "request.model"
                          },
                          [
                            "wan3.0-video"
                          ]
                        ]
                      },
                      {
                        "$gt": [
                          {
                            "$add": [
                              {
                                "$len": {
                                  "$filter": {
                                    "from": {
                                      "$sortByOrder": {
                                        "$ref": "request.images"
                                      }
                                    },
                                    "as": "media",
                                    "where": {
                                      "$in": [
                                        {
                                          "$coalesce": [
                                            {
                                              "$ref": "media.role"
                                            },
                                            "reference_image"
                                          ]
                                        },
                                        [
                                          "reference",
                                          "reference_image"
                                        ]
                                      ]
                                    }
                                  }
                                }
                              },
                              {
                                "$len": {
                                  "$sortByOrder": {
                                    "$ref": "request.videos"
                                  }
                                }
                              },
                              {
                                "$len": {
                                  "$sortByOrder": {
                                    "$ref": "request.audios"
                                  }
                                }
                              }
                            ]
                          },
                          0
                        ]
                      }
                    ]
                  },
                  "then": "reference",
                  "else": null
                }
              }
            },
            "generate_audio": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$or": [
                      {
                        "$in": [
                          {
                            "$ref": "request.model"
                          },
                          [
                            "magi-2"
                          ]
                        ]
                      },
                      {
                        "$in": [
                          {
                            "$ref": "request.model"
                          },
                          [
                            "seedance-2.0",
                            "seedance-2.5",
                            "seedance-2-5-flash"
                          ]
                        ]
                      }
                    ]
                  },
                  "then": {
                    "$coalesce": [
                      {
                        "$ref": "request.output.generateAudio"
                      },
                      {
                        "$ref": "request.generateAudio"
                      }
                    ]
                  },
                  "else": null
                }
              }
            },
            "audio": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$in": [
                      {
                        "$ref": "request.model"
                      },
                      [
                        "wan3.0-video"
                      ]
                    ]
                  },
                  "then": {
                    "$coalesce": [
                      {
                        "$ref": "request.output.generateAudio"
                      },
                      {
                        "$ref": "request.generateAudio"
                      }
                    ]
                  },
                  "else": null
                }
              }
            },
            "watermark": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$or": [
                      {
                        "$in": [
                          {
                            "$ref": "request.model"
                          },
                          [
                            "seedance-2.5",
                            "seedance-2-5-flash"
                          ]
                        ]
                      },
                      {
                        "$in": [
                          {
                            "$ref": "request.model"
                          },
                          [
                            "wan3.0-video"
                          ]
                        ]
                      },
                      {
                        "$and": [
                          {
                            "$in": [
                              {
                                "$ref": "request.model"
                              },
                              [
                                "MiniMax-H3",
                                "MiniMax-H3-Max",
                                "MiniMax-H3-Lite"
                              ]
                            ]
                          },
                          {
                            "$not": {
                              "$and": [
                                {
                                  "$in": [
                                    {
                                      "$ref": "request.model"
                                    },
                                    [
                                      "MiniMax-H3-Max"
                                    ]
                                  ]
                                },
                                {
                                  "$eq": [
                                    {
                                      "$lower": {
                                        "$ref": "request.output.resolution"
                                      }
                                    },
                                    "1080p"
                                  ]
                                }
                              ]
                            }
                          }
                        ]
                      }
                    ]
                  },
                  "then": {
                    "$coalesce": [
                      {
                        "$ref": "request.output.watermark"
                      },
                      {
                        "$ref": "request.watermark"
                      }
                    ]
                  },
                  "else": null
                }
              }
            }
          }
        },
        "poll": {
          "method": "GET",
          "path": "/v1/tasks/{{taskId}}",
          "query": {
            "language": "zh"
          },
          "intervalSeconds": 5
        },
        "response": {
          "taskId": {
            "$coalesce": [
              {
                "$ref": "response.data.0.task_id"
              },
              {
                "$ref": "response.data.id"
              },
              {
                "$ref": "taskId"
              }
            ]
          },
          "status": {
            "$if": {
              "condition": {
                "$ne": [
                  {
                    "$coalesce": [
                      {
                        "$ref": "response.code"
                      },
                      200
                    ]
                  },
                  200
                ]
              },
              "then": "failed",
              "else": {
                "$coalesce": [
                  {
                    "$ref": "response.data.status"
                  },
                  {
                    "$ref": "response.data.0.status"
                  },
                  "pending"
                ]
              }
            }
          },
          "message": {
            "$coalesce": [
              {
                "$ref": "response.data.error.message"
              },
              {
                "$ref": "response.error.message"
              },
              {
                "$ref": "response.message"
              }
            ]
          },
          "errorPaths": [
            "error.code"
          ],
          "videos": {
            "$if": {
              "condition": {
                "$eq": [
                  {
                    "$ref": "response.data.status"
                  },
                  "completed"
                ]
              },
              "then": {
                "$ref": "response.data.result.videos.0.url"
              },
              "else": null
            }
          },
          "usage": {
            "$ref": "response.data.usage"
          },
          "resultEphemeral": true
        }
      }
    ]
  }
}
```
<!-- YINGCE_MANIFEST_CONTRACT_END -->
