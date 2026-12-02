# 人脸检测模型

本目录保存 face-api.js 0.22.2 使用的 SSD MobileNet V1 权重与清单。
来源为参考工具使用的公开模型：https://prompthub.xin/models/ssd_mobilenetv1_model-weights_manifest.json 及清单中的两个分片。
模型与 face-api.js 许可见同目录 LICENSE.face-api.txt。

运行时只从本站按需加载；检测阈值 0.5，选区宽高扩展为检测框的 1.2 倍，最多保留 10 个选区。
