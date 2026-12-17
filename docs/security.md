# 安全边界
仅供本机受控实验。普通容器共享内核，无法为任意公网输入提供强租户隔离。控制服务拥有 Docker 管理权限，禁止面向公网。模型代码同样不可信。不要把凭证写入代码、输出、镜像或截图。
固定镜像与 UID 65532，禁用外网、只读根、work tmpfs、删除全部能力、no-new-privileges、Docker 默认 seccomp、无持久日志。限制需要 Linux cgroup、tmpfs 和宿主支持。创建警告拒绝放行；在本机用 tests/integration.py 检查实际内核值，未验证平台不得假定生效。网络测试只读接口，资源测试只读限额及有限输出，禁止无界耗尽。

API Key 为高熵随机串，持久化 SHA-256；管理员从本机 .env 初始化，仅使用本地回环。/metrics、/readyz 和页面公开到本地；pprof 仅管理员。完整 URL 不应包含 Key。
