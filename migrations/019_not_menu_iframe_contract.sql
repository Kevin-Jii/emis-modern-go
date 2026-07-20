-- The legacy route has no standalone iframe target table. Keep its verified
-- module/route metadata available while the target-url contract is blocked.
INSERT INTO `emis_module` (`module_code`, `module_name`, `source_prefix`, `table_name`, `route_count`)
VALUES ('not_menu_iframe', 'not-menu-iframe', 'not-menu-iframe', 'emis_not_menu_iframe', 1)
ON DUPLICATE KEY UPDATE
  `module_name` = VALUES(`module_name`),
  `source_prefix` = VALUES(`source_prefix`),
  `table_name` = VALUES(`table_name`),
  `route_count` = VALUES(`route_count`),
  `updated_at` = CURRENT_TIMESTAMP;

INSERT INTO `emis_route` (`module_id`, `route_key`, `route_path`, `route_name`, `route_title`, `component_path`, `component_variant`, `route_type`, `is_business`)
SELECT m.`id`, 'not_menu_iframe', NULL, 'not_menu_iframe', 'not menu iframe', 'src/views/not-menu-iframe/index.vue', 'default', 'dynamic_menu', 0
FROM `emis_module` m
WHERE m.`module_code` = 'not_menu_iframe'
  AND NOT EXISTS (
    SELECT 1 FROM `emis_route` r
    WHERE r.`route_key` = 'not_menu_iframe' AND r.`component_variant` = 'default'
  );
