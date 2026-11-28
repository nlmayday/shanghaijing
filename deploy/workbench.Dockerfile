# 工作台计算接口镜像（P0-D15 起用）。二进制在本机交叉编译（linux，静态），镜像里不放工具链。
FROM alpine:3.20

RUN addgroup -S shj && adduser -S -G shj -H -s /sbin/nologin shj
COPY bin/shj-workbench /usr/local/bin/shj-workbench
COPY bin/quest_occupancy.txt /usr/local/share/shj/quest_occupancy.txt

USER shj
EXPOSE 8000
ENTRYPOINT ["/usr/local/bin/shj-workbench"]
