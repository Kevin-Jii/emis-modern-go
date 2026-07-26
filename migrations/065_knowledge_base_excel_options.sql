ALTER TABLE knowledge_base_node_options
  ADD COLUMN pinyin_code VARCHAR(100) NULL AFTER option_value,
  ADD COLUMN wubi_code VARCHAR(100) NULL AFTER pinyin_code,
  ADD COLUMN comment VARCHAR(500) NULL AFTER wubi_code;

ALTER TABLE knowledge_base_nodes
  ADD COLUMN business_domain VARCHAR(100) NULL AFTER node_name,
  ADD COLUMN max_length INT NOT NULL DEFAULT 0 AFTER business_domain,
  DROP CHECK chk_knowledge_nodes_type,
  ADD CONSTRAINT chk_knowledge_nodes_type CHECK (value_type IN ('text', 'date', 'time', 'number', 'list', 'single', 'multiple', 'system_dictionary', 'image'));
