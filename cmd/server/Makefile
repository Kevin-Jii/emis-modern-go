ROOT_DIR := ../..
MIGRATE_TARGETS := migrate-up migrate-up-one migrate-up-to migrate-status migrate-version migrate-validate migrate-down migrate-down-to migrate-redo migrate-create

.PHONY: $(MIGRATE_TARGETS)

$(MIGRATE_TARGETS):
	$(MAKE) -C $(ROOT_DIR) $@ name="$(name)" version="$(version)"
