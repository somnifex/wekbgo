# 繁体转简体词典

[文档中心](../../../docs/README.md) · [转换实现](../simplified.go) · [回归测试](../simplified_test.go)

`TSPhrases.txt` 和 `TSCharacters.txt` 取自 [longbridgeapp/opencc v0.3.13](https://github.com/longbridgeapp/opencc/tree/v0.3.13/dictionary)，保留原始数据。词典由 OpenCC 与 longbridge/opencc 贡献者提供，按 Apache-2.0 许可分发。许可全文见 [LICENSE-WeKnora](../../../LICENSE-WeKnora) 中的 “Terms of the Apache-2.0”。

项目只引入这两份词典。转换器使用 Go 标准库的映射表，依次查询短语和单字词典，在每份词典内优先匹配最长条目并使用第一个候选值。项目未引入原 Go 转换器、`liuzl/da` 或 GPL 许可的 `cedar-go` 实现。

## 校验词典

下表按 Git 仓库中的 LF 换行计算。Windows 工作区若自动转换为 CRLF，可在仓库根目录用 Bash 执行 `git show HEAD:internal/textconv/data/TSCharacters.txt | sha256sum` 核对已提交的版本。另一份词典同理。

| 文件 | SHA-256 |
| --- | --- |
| TSCharacters.txt | 6b5a0a799bea2bb22c001f635eaa3fc2904310f0c08addbff275477a80ecf09a |
| TSPhrases.txt | b2ef895dd4953b4bb77fc8ef8d26a2a9ca6d43a760ed9a1d767672cfafa6324f |

词典更新会影响 FAQ 归一化和已存内容的哈希值。请将词典变更与转换器变更分开审查。在仓库根目录运行 `go test -mod=readonly ./internal/textconv`，其中的历史语料测试覆盖原 v0.3.13 转换器的 13,177 个输入。
