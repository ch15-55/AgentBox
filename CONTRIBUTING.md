# 参与开发
先阅读 docs/security.md。使用单独的开发数据库和随机 .env。保留资源签名检查、终态幂等、队列上限和跨会话隔离。提交前执行 make verify，涉及容器时额外执行 make test-integration。修改协议时同步更新 Runner、Go 解码器、错误分支测试和 IPC 文档。不得提交 .env、业务输出或外部凭证。
