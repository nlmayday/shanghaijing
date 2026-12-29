#!/usr/bin/env bash
# make range 的游戏服守护循环（被 run.sh 引入，测试里也单独引入）。
# 调用方先定义：run_dir，range_build（编译，失败返回非 0），range_launch（在子进程里 exec 启动游戏服）、
# range_banner（启动后的提示）。
#
# 退出码 78（server/cmd/shj-gameserver/exitcode.go 的 exitSetupFailed）表示“按当前设置起不来”（测试角色建不出、
# 设置不合法、端口被占）：不再重试，等 make range-restart（它杀掉下面的 sleep）再编译再起；
# 其余退出（0、被信号结束、运行中崩溃）照旧立即重起，make range-restart 靠这一条。
range_exit_setup_failed=78

range_hold() {
	echo "$1" >&2
	sleep 86400 &
	echo $! >"${run_dir}/server.pid"
	wait "$(cat "${run_dir}/server.pid")" || true
}

range_supervise() {
	local rc
	while [ ! -e "${run_dir}/stop" ]; do
		if ! range_build; then
			range_hold "range: 编译失败，改好后 make range-restart（或 Ctrl-C 退出）"
			continue
		fi
		range_launch &
		echo $! >"${run_dir}/server.pid"
		range_banner
		rc=0
		wait "$(cat "${run_dir}/server.pid")" || rc=$?
		if [ "${rc}" -eq "${range_exit_setup_failed}" ]; then
			range_hold "range: 游戏服启动失败（原因见上面的错误行），不再自动重试；改好设置后 make range-restart（或 Ctrl-C 退出）"
		fi
	done
}
