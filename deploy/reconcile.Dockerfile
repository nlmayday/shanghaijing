# 资产对账定时任务镜像（P2-D12）。二进制在本机交叉编译（同游戏服），镜像里不放工具链和任何密钥：
# 连接串由 compose 从开发机上的 .env 注入；报告与告警日志写进 reconcile 卷。
FROM alpine:3.20

RUN addgroup -S shj && adduser -S -G shj -H -s /sbin/nologin shj \
  && mkdir -p /var/lib/shj/reconcile && chown shj:shj /var/lib/shj/reconcile
COPY bin/shj-reconcile /usr/local/bin/shj-reconcile
COPY reconcile-loop.sh /usr/local/bin/reconcile-loop.sh

USER shj
ENTRYPOINT ["/usr/local/bin/reconcile-loop.sh"]
