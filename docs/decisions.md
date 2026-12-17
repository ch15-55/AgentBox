使用 Go 1.25 ServeMux 原生路径参数，便于直接使用 ResponseController 控制流式写入截止时间。
## 其他取舍
- stdcopy 解复用官方 Docker Attach，避免增加容器网络与宿主目录映射。单连接损坏时整个会话作废。
- 以单机池锁集中维护跨字段不变量，锁内只改内存。FIFO turn 负责顺序，gate 负责排他。代价是热点在高并发时需要继续测量。
- 不把旧容器回填到池，避免变量和文件跨用户污染。空闲容器持续消耗内存。
- 使用随机高熵令牌、哈希查找和 MySQL 撤销记录。依赖不可用时拒绝请求。
- 控制台与 API 同源，避免 CORS 和 URL 密钥。React 原生组件和 CSS 控制主题，Monaco 懒加载。

Windows 使用[项目级 Race 同步库链接](windows-race.md)，使普通测试命令可在本机 GCC 8.1 上工作。
