# 配置
[完整字段](../configs/config.example.yaml) 由 Compose 只读挂载为 /app/config.yaml。原生运行时复制到仓库根 config.yaml。优先级为进程环境 AB_ 加全大写字段名、YAML、config.go 默认值。Compose 默认传 AB_ENABLED，其他覆盖需在 api.environment 声明或修改挂载文件。重启生效。

秒、分钟用 10s、5m。内存与工作区按 MiB，millicpu=500 表示半核。code、output 按 UTF-8 字节，queue 仅计等待位，quota 按 owner。rate 为每秒令牌，burst 为桶上限。MinIdle 可为 0，不能超过 MaxIdle 和 MaxTotal，创建并发只影响未就绪容器。保守配置不建议增大，先核对宿主机内存与 cgroup。
测试命令使用默认资源限制；快速 GC 参数见 http_test.go。
