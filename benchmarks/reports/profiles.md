# 控制面 pprof 采样
开发机，12 次建销、48 次有状态执行，业务耗时 8.42 秒。CPU 窗口 12 秒，其余为负载后快照，锁与阻塞为启用采样后的累计值。

## cpu

~~~
File: api
Build ID: 98ef1a19f7e93ae1f9967fcf732de6826739d458
Type: cpu
Time: 2026-12-17 16:26:53 +08
Duration: 12s, Total samples = 180ms ( 1.50%)
Showing nodes accounting for 180ms, 100% of 180ms total
Showing top 8 nodes out of 137
      flat  flat%   sum%        cum   cum%
     100ms 55.56% 55.56%      100ms 55.56%  internal/runtime/syscall.Syscall6
      30ms 16.67% 72.22%       30ms 16.67%  runtime.futex
      10ms  5.56% 77.78%       10ms  5.56%  reflect.Value.Field
      10ms  5.56% 83.33%       10ms  5.56%  runtime.(*randomOrder).start
      10ms  5.56% 88.89%       10ms  5.56%  runtime.chanrecv
      10ms  5.56% 94.44%       10ms  5.56%  runtime.exitsyscallfast
      10ms  5.56%   100%       10ms  5.56%  runtime.memmove
         0     0%   100%       30ms 16.67%  bufio.(*Writer).Flush
~~~

## heap

~~~
File: api
Build ID: 98ef1a19f7e93ae1f9967fcf732de6826739d458
Type: inuse_space
Time: 2026-12-17 16:27:07 +08
Showing nodes accounting for 9621.75kB, 100% of 9621.75kB total
Showing top 8 nodes out of 74
      flat  flat%   sum%        cum   cum%
    3591kB 37.32% 37.32%     3591kB 37.32%  runtime.allocm
 1762.94kB 18.32% 55.64%  1762.94kB 18.32%  runtime/pprof.StartCPUProfile
 1190.64kB 12.37% 68.02%  1190.64kB 12.37%  bytes.growSlice
 1024.11kB 10.64% 78.66%  1024.11kB 10.64%  encoding/json.typeFields
  516.76kB  5.37% 84.03%   516.76kB  5.37%  runtime.procresize
  512.22kB  5.32% 89.36%   512.22kB  5.32%  runtime.malg
  512.05kB  5.32% 94.68%   512.05kB  5.32%  github.com/prometheus/client_golang/prometheus.(*goCollector).Describe
  512.03kB  5.32%   100%   512.03kB  5.32%  syscall.anyToSockaddr
~~~

## goroutine

~~~
File: api
Build ID: 98ef1a19f7e93ae1f9967fcf732de6826739d458
Type: goroutine
Time: 2026-12-17 16:27:08 +08
Showing nodes accounting for 24, 100% of 24 total
Showing top 8 nodes out of 54
      flat  flat%   sum%        cum   cum%
        22 91.67% 91.67%         22 91.67%  runtime.gopark
         1  4.17% 95.83%          1  4.17%  runtime.goroutineProfileWithLabels
         1  4.17%   100%          1  4.17%  runtime.notetsleepg
         0     0%   100%          4 16.67%  bufio.(*Reader).Peek
         0     0%   100%          2  8.33%  bufio.(*Reader).Read
         0     0%   100%          4 16.67%  bufio.(*Reader).fill
         0     0%   100%          1  4.17%  database/sql.(*DB).connectionOpener
         0     0%   100%          6 25.00%  github.com/go-sql-driver/mysql.(*mysqlConn).startWatcher.func1
~~~

## mutex

~~~
File: api
Build ID: 98ef1a19f7e93ae1f9967fcf732de6826739d458
Type: delay
Time: 2026-12-17 16:27:08 +08
Showing nodes accounting for 23.14ms, 100% of 23.14ms total
Dropped 35 nodes (cum <= 0.12ms)
Showing top 8 nodes out of 102
      flat  flat%   sum%        cum   cum%
   23.14ms   100%   100%    23.14ms   100%  runtime.unlock (inline)
         0     0%   100%     0.12ms  0.52%  bufio.(*Reader).Peek
         0     0%   100%     0.12ms  0.52%  bufio.(*Reader).fill
         0     0%   100%     0.39ms  1.68%  database/sql.(*DB).execDC
         0     0%   100%     0.39ms  1.68%  database/sql.(*Tx).ExecContext
         0     0%   100%     0.39ms  1.68%  database/sql.ctxDriverStmtExec
         0     0%   100%     0.39ms  1.68%  database/sql.resultFromStatement
         0     0%   100%     0.39ms  1.68%  github.com/go-sql-driver/mysql.(*buffer).fill
~~~

## block

~~~
File: api
Build ID: 98ef1a19f7e93ae1f9967fcf732de6826739d458
Type: delay
Time: 2026-12-17 16:27:09 +08
Showing nodes accounting for 274.84s, 99.80% of 275.40s total
Dropped 111 nodes (cum <= 1.38s)
Showing top 8 nodes out of 42
      flat  flat%   sum%        cum   cum%
   274.84s 99.80% 99.80%    274.84s 99.80%  runtime.selectgo
         0     0% 99.80%      4.36s  1.58%  bufio.(*Scanner).Scan
         0     0% 99.80%     60.85s 22.10%  github.com/go-sql-driver/mysql.(*mysqlConn).startWatcher.func1
         0     0% 99.80%         2s  0.73%  github.com/moby/moby/client.(*Client).ContainerStart
         0     0% 99.80%      5.31s  1.93%  github.com/moby/moby/client.(*Client).doRequest
         0     0% 99.80%      2.79s  1.01%  github.com/moby/moby/client.(*Client).post
         0     0% 99.80%      5.26s  1.91%  github.com/moby/moby/client.(*Client).sendRequest
         0     0% 99.80%      5.31s  1.93%  go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp.(*Transport).RoundTrip
~~~
