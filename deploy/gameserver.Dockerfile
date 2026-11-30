# 游戏服镜像（P1-D12）。二进制在本机交叉编译（linux，静态，带构建戳），镜像里不放工具链和任何密钥：
# 连接串、GM 口令与埋点密钥都由 compose 从开发机上的 .env 注入。
FROM alpine:3.20

RUN addgroup -S shj && adduser -S -G shj -H -s /sbin/nologin shj \
  && mkdir -p /var/lib/shj/telemetry && chown shj:shj /var/lib/shj/telemetry
COPY bin/shj-gameserver /usr/local/bin/shj-gameserver
COPY gameserver-entry.sh /usr/local/bin/gameserver-entry.sh

USER shj
EXPOSE 8030 8040
ENTRYPOINT ["/usr/local/bin/gameserver-entry.sh"]
CMD ["serve"]
