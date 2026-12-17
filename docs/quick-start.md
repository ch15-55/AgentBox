# 本地启动
安装 Docker Engine 或 Docker Desktop，启用 Linux 容器、Compose v2 和默认 seccomp。还需要 Python 3.11+。在仓库根目录执行

```sh
python scripts/setup.py
docker build -t agentbox-runner:local runner
docker compose up -d --build
curl -fsS http://127.0.0.1:18080/readyz
python examples/demo.py
```

初次拉取较慢。四个依赖均为 true 后打开 http://127.0.0.1:18080 ，从本机 .env 复制 ADMIN_KEY，在控制台粘贴。浏览器仅保留在 sessionStorage，离开公用设备前退出。密钥只在首次建库时初始化，修改文件不会覆盖旧管理员。请勿提交 .env。

实验室中新建会话，先运行 x = 100，再运行 print(x + 50)。切换会话可验证隔离。删除会话将永久丢失变量和临时文件。
