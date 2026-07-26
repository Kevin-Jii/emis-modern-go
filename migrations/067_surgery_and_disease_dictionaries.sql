ALTER TABLE knowledge_base_node_options
  ADD COLUMN version BIGINT NOT NULL DEFAULT 1 AFTER status,
  ADD KEY idx_knowledge_options_value_search (project_id, node_id, option_value),
  ADD KEY idx_knowledge_options_text_search (project_id, node_id, option_text),
  ADD KEY idx_knowledge_options_pinyin_search (project_id, node_id, pinyin_code),
  ADD KEY idx_knowledge_options_wubi_search (project_id, node_id, wubi_code);

UPDATE knowledge_bases
SET base_code='SURGERY_DICTIONARY', base_name='手术字典', description='手术编码维护', order_num=16
WHERE base_code='ZSK_BFSSZD';

UPDATE knowledge_bases
SET base_code='DISEASE_DICTIONARY', base_name='疾病字典', description='疾病编码维护', order_num=17
WHERE base_code='cm3_1785093839979';

INSERT INTO knowledge_bases(project_id, base_code, base_name, description, order_num, status, created_by, updated_by)
SELECT project_id, 'SURGERY_DICTIONARY', '手术字典', '手术编码维护', 16, '0', 0, 0
FROM projects p
WHERE NOT EXISTS (
  SELECT 1 FROM knowledge_bases kb WHERE kb.project_id=p.project_id AND kb.base_code='SURGERY_DICTIONARY'
);

INSERT INTO knowledge_bases(project_id, base_code, base_name, description, order_num, status, created_by, updated_by)
SELECT project_id, 'DISEASE_DICTIONARY', '疾病字典', '疾病编码维护', 17, '0', 0, 0
FROM projects p
WHERE NOT EXISTS (
  SELECT 1 FROM knowledge_bases kb WHERE kb.project_id=p.project_id AND kb.base_code='DISEASE_DICTIONARY'
);

UPDATE knowledge_base_nodes n
JOIN knowledge_bases kb ON kb.project_id=n.project_id AND kb.knowledge_base_id=n.knowledge_base_id
SET n.node_code='DISEASE_DICTIONARY_ITEMS', n.node_name='疾病字典', n.value_type='list', n.status='0'
WHERE kb.base_code='DISEASE_DICTIONARY' AND n.node_code='cm3_1785093839979';

INSERT INTO knowledge_base_nodes(
  project_id, knowledge_base_id, parent_id, identifier, node_code, node_name, business_domain,
  max_length, value_type, dictionary_type, order_num, status, created_by, updated_by
)
SELECT kb.project_id, kb.knowledge_base_id, 0, NULL,
  CASE kb.base_code
    WHEN 'SURGERY_DICTIONARY' THEN 'SURGERY_DICTIONARY_ITEMS'
    ELSE 'DISEASE_DICTIONARY_ITEMS'
  END,
  CASE kb.base_code
    WHEN 'SURGERY_DICTIONARY' THEN '手术字典'
    ELSE '疾病字典'
  END,
  NULL, 0, 'list', NULL, 0, '0', 0, 0
FROM knowledge_bases kb
WHERE kb.base_code IN ('SURGERY_DICTIONARY', 'DISEASE_DICTIONARY')
  AND NOT EXISTS (
    SELECT 1 FROM knowledge_base_nodes n
    WHERE n.project_id=kb.project_id AND n.knowledge_base_id=kb.knowledge_base_id
      AND n.node_code IN ('SURGERY_DICTIONARY_ITEMS', 'DISEASE_DICTIONARY_ITEMS')
  );

INSERT INTO platform_menus(group_key, group_name, group_order, menu_name, path, permission_code, icon, order_num)
VALUES
  ('settings', '系统设置', 30, '手术字典', '/surgery-dictionary', 'system:knowledge-base:read', 'Stethoscope', 16),
  ('settings', '系统设置', 30, '疾病字典', '/disease-dictionary', 'system:knowledge-base:read', 'BookHeart', 17)
ON DUPLICATE KEY UPDATE
  group_name=VALUES(group_name),
  group_order=VALUES(group_order),
  permission_code=VALUES(permission_code),
  icon=VALUES(icon),
  order_num=VALUES(order_num),
  visible='0',
  status='0';
