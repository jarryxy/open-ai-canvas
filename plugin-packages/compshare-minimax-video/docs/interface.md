# 优云智算 MiniMax H3 接口字段

## 协议身份

- 插件 ID：`compshare-minimax-video`。
- Provider ID：`compshare-minimax-video`。
- 能力：`video`。
- 默认 Base URL：`https://cp.compshare.cn`。
- 鉴权驱动：`bearer`。
- 创建：`POST /minimax/v2/video_generation`。
- 查询：`GET /minimax/v2/query/video_generation/{{taskId}}`。

## 配置字段

| 字段 | 类型 | 必填 | 含义 |
| --- | --- | --- | --- |
| `apiKey` | secret | 是 | API Key |

## 统一字段映射

| 统一字段 | 类型 | 必填 | 上游映射 | 说明 |
| --- | --- | --- | --- | --- |
| `model` | string | 是 | `model` | MiniMax-H3。 |
| `prompt` | string | 否 | `content[type=text].text` | 最多 10000 字符；纯文生视频不能为空。参考素材使用 <Picture N>、<Video N>、<Audio N>。 |
| `images` | media[] | 否 | `content[type=image_url]` | 首尾帧各 1 张或最多 9 张参考图；两种模式互斥。 |
| `videos` | media[] | 否 | `content[type=video_url]` | 最多 3 个参考视频。 |
| `audios` | media[] | 否 | `content[type=audio_url]` | 最多 3 个参考音频，可单独使用。 |
| `duration` | integer | 是 | `duration` | 4–30 秒整数。 |
| `resolution` | string | 否 | `resolution` | 480P、768P、1080P、2K、4K；默认 768P。 |
| `aspectRatio` | string | 否 | `ratio` | 默认 16:9，可显式选择 adaptive。 |
| `generateAudio` | boolean | 否 | `mute_audio` | 取反：生成声音时不静音。 |
| `watermark` | boolean | 否 | `aigc_watermark` | AIGC 水印开关。 |
| `use_context_ir` | boolean | 否 | `use_context_ir` | providerOptions.compshare-minimax-video.use_context_ir，默认关闭；开启每任务额外收取 5 优云积分。 |
| `skill_id` | string | 否 | `skill_id` | providerOptions.compshare-minimax-video.skill_id，必须同时开启 use_context_ir。 |

## 上游请求模板逐字段清单

下表由插件请求模板生成，覆盖 body、query、headers 和 multipart 文件声明中的每个字段。

| 上游位置 | 值或转换表达式 |
| --- | --- |
| `create.method` | `"POST"` |
| `create.path` | `"/minimax/v2/video_generation"` |
| `create.contentType` | `"application/json"` |
| `create.body.model` | `{"$ref":"request.model"}` |
| `create.body.content` | `{"$concatArrays":[{"$if":{"condition":{"$gt":[{"$len":{"$ref":"request.prompt"}},0]},"then":[{"type":"text","text":{"$ref":"request.prompt"}}],"else":[]}},{"$map":{"from":{"$sortByOrder":{"$coalesce":[{"$ref":"request.images"},{"$filter":{"from":{"$ref":"request.inputs"},"as":"media","where":{"$eq":[{"$ref":"media.kind"},"image"]}}}]}},"as":"media","in":{"type":"image_url","image_url":{"url":{"$ref":"media.value"}},"role":{"$if":{"condition":{"$in":[{"$ref":"media.role"},["first_frame","last_frame"]]},"then":{"$ref":"media.role"},"else":"reference_image"}}}}},{"$map":{"from":{"$sortByOrder":{"$coalesce":[{"$ref":"request.videos"},{"$filter":{"from":{"$ref":"request.inputs"},"as":"media","where":{"$eq":[{"$ref":"media.kind"},"video"]}}}]}},"as":"media","in":{"type":"video_url","video_url":{"url":{"$ref":"media.value"}},"role":"reference_video"}}},{"$map":{"from":{"$sortByOrder":{"$coalesce":[{"$ref":"request.audios"},{"$filter":{"from":{"$ref":"request.inputs"},"as":"media","where":{"$eq":[{"$ref":"media.kind"},"audio"]}}}]}},"as":"media","in":{"type":"audio_url","audio_url":{"url":{"$ref":"media.value"}},"role":"reference_audio"}}}]}` |
| `create.body.duration` | `{"$coalesce":[{"$ref":"request.output.duration"},{"$ref":"request.duration"}]}` |
| `create.body.resolution` | `{"$upper":{"$coalesce":[{"$ref":"request.output.resolution"},{"$ref":"request.resolution"},"768P"]}}` |
| `create.body.ratio` | `{"$coalesce":[{"$ref":"request.output.aspectRatio"},{"$ref":"request.aspectRatio"},"16:9"]}` |
| `create.body.mute_audio` | `{"$not":{"$ref":"request.output.generateAudio"}}` |
| `create.body.aigc_watermark` | `{"$ref":"request.output.watermark"}` |
| `create.body.use_context_ir` | `{"$coalesce":[{"$ref":"request.providerOptions.compshare-minimax-video.use_context_ir"},false]}` |
| `create.body.skill_id` | `{"$omitEmpty":{"$ref":"request.providerOptions.compshare-minimax-video.skill_id"}}` |
| `create.originPath` | `true` |
| `poll.method` | `"GET"` |
| `poll.path` | `"/minimax/v2/query/video_generation/{{taskId}}"` |
| `poll.originPath` | `true` |

## Provider 扩展键

- `providerOptions.compshare-minimax-video.skill_id`
- `providerOptions.compshare-minimax-video.use_context_ir`

动态模型或工作流允许使用文档声明的完整 `parameters/input/extra_body` 对象；该对象是协议本身的开放 schema，不会被宿主裁剪。

## 响应映射逐字段清单

| 映射位置 | 上游路径或转换表达式 |
| --- | --- |
| `response.taskId` | `{"$coalesce":[{"$ref":"response.task.id"},{"$ref":"response.task_id"},{"$ref":"taskId"}]}` |
| `response.status` | `{"$if":{"condition":{"$eq":[{"$ref":"response.task.status"},"blocked"]},"then":"failed","else":{"$if":{"condition":{"$in":[{"$ref":"response.task.status"},["scheduled","moderating","queued"]]},"then":"pending","else":{"$coalesce":[{"$ref":"response.task.status"},"pending"]}}}}}` |
| `response.message` | `{"$coalesce":[{"$ref":"response.task.error.message"},{"$ref":"response.error.message"},{"$ref":"response.Message"},{"$ref":"response.error"}]}` |
| `response.errorPaths[0]` | `"task.error.code"` |
| `response.errorPaths[1]` | `"error.http_code"` |
| `response.errorPaths[2]` | `"RetCode"` |
| `response.videos` | `{"$if":{"condition":{"$eq":[{"$ref":"response.task.status"},"succeeded"]},"then":{"$ref":"response.task.content.url"},"else":null}}` |
| `response.usage` | `{"$ref":"response.task.usage"}` |
| `response.resultEphemeral` | `true` |

## 响应与错误

插件把上游 task/status/text/media/usage 映射为统一结果。临时媒体 URL 标记为 ephemeral，由宿主立即下载持久化。HTTP 错误、业务 code 和 error object 保持失败语义，不包装成成功。

## 兼容边界

依据 https://www.compshare.cn/docs/minimax-h3/api/minimax-h3-video-api 。必须使用视频工作台创建的 sk-ml- 专属 Key。首尾帧各最多一张，支持单独尾帧，不能混用参考素材。图片/视频/音频最多 9/3/3 个且合计不超过 12。参考视频和音频每段 2–15.08 秒、各类合计不超过 15.08 秒，图片尺寸和总请求体 72 MiB 等限制由上游最终校验。1080P 在 16–30 秒时及 2K/4K 使用后置超分，可能降级为 768P。未开放回调、预约、取消、积分或 Skill 管理接口；skill_id 仅引用已有 Skill。默认关闭另行计费的提示词优化，可通过扩展参数开启。目录人民币秒价由管理员指定，不代表优云积分兑换率或完整账单。

<!-- YINGCE_MANIFEST_CONTRACT_START -->
## Manifest 完整接口定义

以下 JSON 与插件包内实际 `manifest.json` 逐字段一致，覆盖插件身份、权限、配置、鉴权、参数、校验、创建、Agent、查询、取消、结果下载、响应和 Agent 响应映射。`documentation` 字段的值就是当前完整文档；为避免文档在自身内部无限递归，JSON 中仅用等义占位文本表示正文。

```json
{
  "apiVersion": "yingce.plugin/v2",
  "id": "compshare-minimax-video",
  "name": "优云智算 MiniMax H3",
  "version": "1.0.1",
  "author": "优云智算 / 影策",
  "description": "优云智算 MiniMax H3 独立请求协议插件。",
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
        "id": "compshare-minimax-video",
        "label": "优云智算 MiniMax H3",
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
        "baseUrl": "https://cp.compshare.cn",
        "requiresPublicMediaUrls": true,
        "auth": {
          "type": "bearer",
          "field": "apiKey"
        },
        "videoReferences": {
          "layout": "content",
          "token": "<Picture {n}>",
          "dramaTailFrame": "parallel-only"
        },
        "parameters": [
          {
            "name": "model",
            "type": "string",
            "required": true,
            "mapping": "model",
            "description": "MiniMax-H3。"
          },
          {
            "name": "prompt",
            "type": "string",
            "required": false,
            "mapping": "content[type=text].text",
            "description": "最多 10000 字符；纯文生视频不能为空。参考素材使用 <Picture N>、<Video N>、<Audio N>。"
          },
          {
            "name": "images",
            "type": "media[]",
            "required": false,
            "mapping": "content[type=image_url]",
            "description": "首尾帧各 1 张或最多 9 张参考图；两种模式互斥。"
          },
          {
            "name": "videos",
            "type": "media[]",
            "required": false,
            "mapping": "content[type=video_url]",
            "description": "最多 3 个参考视频。"
          },
          {
            "name": "audios",
            "type": "media[]",
            "required": false,
            "mapping": "content[type=audio_url]",
            "description": "最多 3 个参考音频，可单独使用。"
          },
          {
            "name": "duration",
            "type": "integer",
            "required": true,
            "mapping": "duration",
            "description": "4–30 秒整数。"
          },
          {
            "name": "resolution",
            "type": "string",
            "required": false,
            "mapping": "resolution",
            "description": "480P、768P、1080P、2K、4K；默认 768P。"
          },
          {
            "name": "aspectRatio",
            "type": "string",
            "required": false,
            "mapping": "ratio",
            "description": "默认 16:9，可显式选择 adaptive。"
          },
          {
            "name": "generateAudio",
            "type": "boolean",
            "required": false,
            "mapping": "mute_audio",
            "description": "取反：生成声音时不静音。"
          },
          {
            "name": "watermark",
            "type": "boolean",
            "required": false,
            "mapping": "aigc_watermark",
            "description": "AIGC 水印开关。"
          },
          {
            "name": "use_context_ir",
            "type": "boolean",
            "required": false,
            "mapping": "use_context_ir",
            "description": "providerOptions.compshare-minimax-video.use_context_ir，默认关闭；开启每任务额外收取 5 优云积分。"
          },
          {
            "name": "skill_id",
            "type": "string",
            "required": false,
            "mapping": "skill_id",
            "description": "providerOptions.compshare-minimax-video.skill_id，必须同时开启 use_context_ir。"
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
                  "MiniMax-H3",
                  "minimax-h3-lite"
                ]
              ]
            },
            "message": "不支持的优云智算 MiniMax H3 模型"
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
                        {
                          "$ref": "request.duration"
                        }
                      ]
                    },
                    4
                  ]
                },
                {
                  "$lte": [
                    {
                      "$coalesce": [
                        {
                          "$ref": "request.output.duration"
                        },
                        {
                          "$ref": "request.duration"
                        }
                      ]
                    },
                    30
                  ]
                },
                {
                  "$eq": [
                    {
                      "$coalesce": [
                        {
                          "$ref": "request.output.duration"
                        },
                        {
                          "$ref": "request.duration"
                        }
                      ]
                    },
                    {
                      "$toInt": {
                        "$coalesce": [
                          {
                            "$ref": "request.output.duration"
                          },
                          {
                            "$ref": "request.duration"
                          }
                        ]
                      }
                    }
                  ]
                }
              ]
            },
            "message": "视频时长必须是 4–30 秒整数"
          },
          {
            "assert": {
              "$in": [
                {
                  "$upper": {
                    "$coalesce": [
                      {
                        "$ref": "request.output.resolution"
                      },
                      {
                        "$ref": "request.resolution"
                      },
                      "768P"
                    ]
                  }
                },
                [
                  "480P",
                  "768P",
                  "1080P",
                  "2K",
                  "4K"
                ]
              ]
            },
            "message": "不支持的视频分辨率"
          },
          {
            "assert": {
              "$in": [
                {
                  "$coalesce": [
                    {
                      "$ref": "request.output.aspectRatio"
                    },
                    {
                      "$ref": "request.aspectRatio"
                    },
                    "16:9"
                  ]
                },
                [
                  "adaptive",
                  "21:9",
                  "16:9",
                  "4:3",
                  "1:1",
                  "3:4",
                  "9:16"
                ]
              ]
            },
            "message": "不支持的视频比例"
          },
          {
            "assert": {
              "$lte": [
                {
                  "$len": {
                    "$ref": "request.prompt"
                  }
                },
                10000
              ]
            },
            "message": "提示词最多 10000 字符"
          },
          {
            "assert": {
              "$or": [
                {
                  "$gt": [
                    {
                      "$add": [
                        {
                          "$len": {
                            "$sortByOrder": {
                              "$coalesce": [
                                {
                                  "$ref": "request.images"
                                },
                                {
                                  "$filter": {
                                    "from": {
                                      "$ref": "request.inputs"
                                    },
                                    "as": "media",
                                    "where": {
                                      "$eq": [
                                        {
                                          "$ref": "media.kind"
                                        },
                                        "image"
                                      ]
                                    }
                                  }
                                }
                              ]
                            }
                          }
                        },
                        {
                          "$len": {
                            "$sortByOrder": {
                              "$coalesce": [
                                {
                                  "$ref": "request.videos"
                                },
                                {
                                  "$filter": {
                                    "from": {
                                      "$ref": "request.inputs"
                                    },
                                    "as": "media",
                                    "where": {
                                      "$eq": [
                                        {
                                          "$ref": "media.kind"
                                        },
                                        "video"
                                      ]
                                    }
                                  }
                                }
                              ]
                            }
                          }
                        },
                        {
                          "$len": {
                            "$sortByOrder": {
                              "$coalesce": [
                                {
                                  "$ref": "request.audios"
                                },
                                {
                                  "$filter": {
                                    "from": {
                                      "$ref": "request.inputs"
                                    },
                                    "as": "media",
                                    "where": {
                                      "$eq": [
                                        {
                                          "$ref": "media.kind"
                                        },
                                        "audio"
                                      ]
                                    }
                                  }
                                }
                              ]
                            }
                          }
                        }
                      ]
                    },
                    0
                  ]
                },
                {
                  "$ne": [
                    {
                      "$trim": {
                        "$ref": "request.prompt"
                      }
                    },
                    ""
                  ]
                }
              ]
            },
            "message": "纯文生视频必须提供提示词"
          },
          {
            "assert": {
              "$lte": [
                {
                  "$len": {
                    "$sortByOrder": {
                      "$coalesce": [
                        {
                          "$ref": "request.images"
                        },
                        {
                          "$filter": {
                            "from": {
                              "$ref": "request.inputs"
                            },
                            "as": "media",
                            "where": {
                              "$eq": [
                                {
                                  "$ref": "media.kind"
                                },
                                "image"
                              ]
                            }
                          }
                        }
                      ]
                    }
                  }
                },
                9
              ]
            },
            "message": "最多 9 张参考图片"
          },
          {
            "assert": {
              "$lte": [
                {
                  "$len": {
                    "$sortByOrder": {
                      "$coalesce": [
                        {
                          "$ref": "request.videos"
                        },
                        {
                          "$filter": {
                            "from": {
                              "$ref": "request.inputs"
                            },
                            "as": "media",
                            "where": {
                              "$eq": [
                                {
                                  "$ref": "media.kind"
                                },
                                "video"
                              ]
                            }
                          }
                        }
                      ]
                    }
                  }
                },
                3
              ]
            },
            "message": "最多 3 个参考视频"
          },
          {
            "assert": {
              "$lte": [
                {
                  "$len": {
                    "$sortByOrder": {
                      "$coalesce": [
                        {
                          "$ref": "request.audios"
                        },
                        {
                          "$filter": {
                            "from": {
                              "$ref": "request.inputs"
                            },
                            "as": "media",
                            "where": {
                              "$eq": [
                                {
                                  "$ref": "media.kind"
                                },
                                "audio"
                              ]
                            }
                          }
                        }
                      ]
                    }
                  }
                },
                3
              ]
            },
            "message": "最多 3 个参考音频"
          },
          {
            "assert": {
              "$lte": [
                {
                  "$add": [
                    {
                      "$len": {
                        "$sortByOrder": {
                          "$coalesce": [
                            {
                              "$ref": "request.images"
                            },
                            {
                              "$filter": {
                                "from": {
                                  "$ref": "request.inputs"
                                },
                                "as": "media",
                                "where": {
                                  "$eq": [
                                    {
                                      "$ref": "media.kind"
                                    },
                                    "image"
                                  ]
                                }
                              }
                            }
                          ]
                        }
                      }
                    },
                    {
                      "$len": {
                        "$sortByOrder": {
                          "$coalesce": [
                            {
                              "$ref": "request.videos"
                            },
                            {
                              "$filter": {
                                "from": {
                                  "$ref": "request.inputs"
                                },
                                "as": "media",
                                "where": {
                                  "$eq": [
                                    {
                                      "$ref": "media.kind"
                                    },
                                    "video"
                                  ]
                                }
                              }
                            }
                          ]
                        }
                      }
                    },
                    {
                      "$len": {
                        "$sortByOrder": {
                          "$coalesce": [
                            {
                              "$ref": "request.audios"
                            },
                            {
                              "$filter": {
                                "from": {
                                  "$ref": "request.inputs"
                                },
                                "as": "media",
                                "where": {
                                  "$eq": [
                                    {
                                      "$ref": "media.kind"
                                    },
                                    "audio"
                                  ]
                                }
                              }
                            }
                          ]
                        }
                      }
                    }
                  ]
                },
                12
              ]
            },
            "message": "参考图片、视频和音频合计最多 12 个"
          },
          {
            "assert": {
              "$lte": [
                {
                  "$len": {
                    "$filter": {
                      "from": {
                        "$sortByOrder": {
                          "$coalesce": [
                            {
                              "$ref": "request.images"
                            },
                            {
                              "$filter": {
                                "from": {
                                  "$ref": "request.inputs"
                                },
                                "as": "media",
                                "where": {
                                  "$eq": [
                                    {
                                      "$ref": "media.kind"
                                    },
                                    "image"
                                  ]
                                }
                              }
                            }
                          ]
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
            "message": "首帧和尾帧各最多 1 张"
          },
          {
            "assert": {
              "$lte": [
                {
                  "$len": {
                    "$filter": {
                      "from": {
                        "$sortByOrder": {
                          "$coalesce": [
                            {
                              "$ref": "request.images"
                            },
                            {
                              "$filter": {
                                "from": {
                                  "$ref": "request.inputs"
                                },
                                "as": "media",
                                "where": {
                                  "$eq": [
                                    {
                                      "$ref": "media.kind"
                                    },
                                    "image"
                                  ]
                                }
                              }
                            }
                          ]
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
            "message": "首帧和尾帧各最多 1 张"
          },
          {
            "assert": {
              "$or": [
                {
                  "$eq": [
                    {
                      "$len": {
                        "$filter": {
                          "from": {
                            "$sortByOrder": {
                              "$coalesce": [
                                {
                                  "$ref": "request.images"
                                },
                                {
                                  "$filter": {
                                    "from": {
                                      "$ref": "request.inputs"
                                    },
                                    "as": "media",
                                    "where": {
                                      "$eq": [
                                        {
                                          "$ref": "media.kind"
                                        },
                                        "image"
                                      ]
                                    }
                                  }
                                }
                              ]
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
                {
                  "$eq": [
                    {
                      "$add": [
                        {
                          "$len": {
                            "$sortByOrder": {
                              "$coalesce": [
                                {
                                  "$ref": "request.images"
                                },
                                {
                                  "$filter": {
                                    "from": {
                                      "$ref": "request.inputs"
                                    },
                                    "as": "media",
                                    "where": {
                                      "$eq": [
                                        {
                                          "$ref": "media.kind"
                                        },
                                        "image"
                                      ]
                                    }
                                  }
                                }
                              ]
                            }
                          }
                        },
                        {
                          "$len": {
                            "$sortByOrder": {
                              "$coalesce": [
                                {
                                  "$ref": "request.videos"
                                },
                                {
                                  "$filter": {
                                    "from": {
                                      "$ref": "request.inputs"
                                    },
                                    "as": "media",
                                    "where": {
                                      "$eq": [
                                        {
                                          "$ref": "media.kind"
                                        },
                                        "video"
                                      ]
                                    }
                                  }
                                }
                              ]
                            }
                          }
                        },
                        {
                          "$len": {
                            "$sortByOrder": {
                              "$coalesce": [
                                {
                                  "$ref": "request.audios"
                                },
                                {
                                  "$filter": {
                                    "from": {
                                      "$ref": "request.inputs"
                                    },
                                    "as": "media",
                                    "where": {
                                      "$eq": [
                                        {
                                          "$ref": "media.kind"
                                        },
                                        "audio"
                                      ]
                                    }
                                  }
                                }
                              ]
                            }
                          }
                        }
                      ]
                    },
                    {
                      "$len": {
                        "$filter": {
                          "from": {
                            "$sortByOrder": {
                              "$coalesce": [
                                {
                                  "$ref": "request.images"
                                },
                                {
                                  "$filter": {
                                    "from": {
                                      "$ref": "request.inputs"
                                    },
                                    "as": "media",
                                    "where": {
                                      "$eq": [
                                        {
                                          "$ref": "media.kind"
                                        },
                                        "image"
                                      ]
                                    }
                                  }
                                }
                              ]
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
                    }
                  ]
                }
              ]
            },
            "message": "首尾帧不能与参考图片、视频或音频混用"
          },
          {
            "assert": {
              "$or": [
                {
                  "$eq": [
                    {
                      "$len": {
                        "$ref": "request.providerOptions.compshare-minimax-video.skill_id"
                      }
                    },
                    0
                  ]
                },
                {
                  "$eq": [
                    {
                      "$coalesce": [
                        {
                          "$ref": "request.providerOptions.compshare-minimax-video.use_context_ir"
                        },
                        false
                      ]
                    },
                    true
                  ]
                }
              ]
            },
            "message": "使用 Skill 必须开启 use_context_ir"
          }
        ],
        "create": {
          "method": "POST",
          "path": "/minimax/v2/video_generation",
          "contentType": "application/json",
          "body": {
            "model": {
              "$ref": "request.model"
            },
            "content": {
              "$concatArrays": [
                {
                  "$if": {
                    "condition": {
                      "$gt": [
                        {
                          "$len": {
                            "$ref": "request.prompt"
                          }
                        },
                        0
                      ]
                    },
                    "then": [
                      {
                        "type": "text",
                        "text": {
                          "$ref": "request.prompt"
                        }
                      }
                    ],
                    "else": []
                  }
                },
                {
                  "$map": {
                    "from": {
                      "$sortByOrder": {
                        "$coalesce": [
                          {
                            "$ref": "request.images"
                          },
                          {
                            "$filter": {
                              "from": {
                                "$ref": "request.inputs"
                              },
                              "as": "media",
                              "where": {
                                "$eq": [
                                  {
                                    "$ref": "media.kind"
                                  },
                                  "image"
                                ]
                              }
                            }
                          }
                        ]
                      }
                    },
                    "as": "media",
                    "in": {
                      "type": "image_url",
                      "image_url": {
                        "url": {
                          "$ref": "media.value"
                        }
                      },
                      "role": {
                        "$if": {
                          "condition": {
                            "$in": [
                              {
                                "$ref": "media.role"
                              },
                              [
                                "first_frame",
                                "last_frame"
                              ]
                            ]
                          },
                          "then": {
                            "$ref": "media.role"
                          },
                          "else": "reference_image"
                        }
                      }
                    }
                  }
                },
                {
                  "$map": {
                    "from": {
                      "$sortByOrder": {
                        "$coalesce": [
                          {
                            "$ref": "request.videos"
                          },
                          {
                            "$filter": {
                              "from": {
                                "$ref": "request.inputs"
                              },
                              "as": "media",
                              "where": {
                                "$eq": [
                                  {
                                    "$ref": "media.kind"
                                  },
                                  "video"
                                ]
                              }
                            }
                          }
                        ]
                      }
                    },
                    "as": "media",
                    "in": {
                      "type": "video_url",
                      "video_url": {
                        "url": {
                          "$ref": "media.value"
                        }
                      },
                      "role": "reference_video"
                    }
                  }
                },
                {
                  "$map": {
                    "from": {
                      "$sortByOrder": {
                        "$coalesce": [
                          {
                            "$ref": "request.audios"
                          },
                          {
                            "$filter": {
                              "from": {
                                "$ref": "request.inputs"
                              },
                              "as": "media",
                              "where": {
                                "$eq": [
                                  {
                                    "$ref": "media.kind"
                                  },
                                  "audio"
                                ]
                              }
                            }
                          }
                        ]
                      }
                    },
                    "as": "media",
                    "in": {
                      "type": "audio_url",
                      "audio_url": {
                        "url": {
                          "$ref": "media.value"
                        }
                      },
                      "role": "reference_audio"
                    }
                  }
                }
              ]
            },
            "duration": {
              "$coalesce": [
                {
                  "$ref": "request.output.duration"
                },
                {
                  "$ref": "request.duration"
                }
              ]
            },
            "resolution": {
              "$upper": {
                "$coalesce": [
                  {
                    "$ref": "request.output.resolution"
                  },
                  {
                    "$ref": "request.resolution"
                  },
                  "768P"
                ]
              }
            },
            "ratio": {
              "$coalesce": [
                {
                  "$ref": "request.output.aspectRatio"
                },
                {
                  "$ref": "request.aspectRatio"
                },
                "16:9"
              ]
            },
            "mute_audio": {
              "$not": {
                "$ref": "request.output.generateAudio"
              }
            },
            "aigc_watermark": {
              "$ref": "request.output.watermark"
            },
            "use_context_ir": {
              "$coalesce": [
                {
                  "$ref": "request.providerOptions.compshare-minimax-video.use_context_ir"
                },
                false
              ]
            },
            "skill_id": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.compshare-minimax-video.skill_id"
              }
            }
          },
          "originPath": true
        },
        "poll": {
          "method": "GET",
          "path": "/minimax/v2/query/video_generation/{{taskId}}",
          "originPath": true
        },
        "response": {
          "taskId": {
            "$coalesce": [
              {
                "$ref": "response.task.id"
              },
              {
                "$ref": "response.task_id"
              },
              {
                "$ref": "taskId"
              }
            ]
          },
          "status": {
            "$if": {
              "condition": {
                "$eq": [
                  {
                    "$ref": "response.task.status"
                  },
                  "blocked"
                ]
              },
              "then": "failed",
              "else": {
                "$if": {
                  "condition": {
                    "$in": [
                      {
                        "$ref": "response.task.status"
                      },
                      [
                        "scheduled",
                        "moderating",
                        "queued"
                      ]
                    ]
                  },
                  "then": "pending",
                  "else": {
                    "$coalesce": [
                      {
                        "$ref": "response.task.status"
                      },
                      "pending"
                    ]
                  }
                }
              }
            }
          },
          "message": {
            "$coalesce": [
              {
                "$ref": "response.task.error.message"
              },
              {
                "$ref": "response.error.message"
              },
              {
                "$ref": "response.Message"
              },
              {
                "$ref": "response.error"
              }
            ]
          },
          "errorPaths": [
            "task.error.code",
            "error.http_code",
            "RetCode"
          ],
          "videos": {
            "$if": {
              "condition": {
                "$eq": [
                  {
                    "$ref": "response.task.status"
                  },
                  "succeeded"
                ]
              },
              "then": {
                "$ref": "response.task.content.url"
              },
              "else": null
            }
          },
          "usage": {
            "$ref": "response.task.usage"
          },
          "resultEphemeral": true
        }
      }
    ]
  }
}
```
<!-- YINGCE_MANIFEST_CONTRACT_END -->
