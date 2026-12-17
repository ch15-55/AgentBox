# 本地 API
[OpenAPI](openapi.yaml) 也由 GET /openapi.yaml 提供。先把 .env 中的 ADMIN_KEY 设置为本机进程变量。下面使用 Bash，勿将真实密钥直接写进命令历史。

```sh
base=http://127.0.0.1:18080/api/v1
auth="Authorization: Bearer $ADMIN_KEY"
sid=$(curl -fsS -X POST -H "$auth" "$base/sessions" | python -c 'import json,sys; print(json.load(sys.stdin)["ID"])')
curl -fsS -H "$auth" -d '{"code":"x=100"}' "$base/sessions/$sid/executions"
curl -N -H "$auth" -d '{"code":"print(x+50)"}' "$base/sessions/$sid/execute-stream"
curl -fsS -X DELETE -H "$auth" "$base/sessions/$sid"
```

POST executions/{id}/cancel 取消 queued 帧中 execution_id 对应任务。GET executions 和 api-keys 支持 ?page=1 起每页 100 项。POST api-keys 传 {"Owner":"alice","Scope":"execute","Hours":24}，用户标识用小写 ASCII 字母、数字、下划线及短横线。Hours 为 0 表示不自动过期。read 只读，execute 可操作同所有者资源，仅管理员管理密钥。详情见 [错误](error-handling.md)。
