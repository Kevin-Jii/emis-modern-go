# 文件名称：Makefile
# 功能说明：把服务目录中的迁移命令转发到仓库根目录统一执行。
# Git 用户：Sigma <jeckwell@126.com>
# 记录时间：2026-07-29 03:22:48 +0800

ROOT_DIR := ../..
MIGRATE_TARGETS := migrate-up migrate-up-one migrate-up-to migrate-status migrate-version migrate-validate migrate-down migrate-down-to migrate-redo migrate-create

.PHONY: $(MIGRATE_TARGETS)

$(MIGRATE_TARGETS):
	$(MAKE) -C $(ROOT_DIR) $@ name="$(name)" version="$(version)"
