-- +goose Up

-- 为每个已启用项目提供一份可直接预览的草稿模板。草稿不会被业务展示接口读取，
-- 管理员可在时间轴维护页确认阶段、节点和时限后再主动发布。
INSERT INTO timeline_definitions (
  project_id, timeline_code, timeline_name, description, status, definition_json,
  version, created_by, updated_by
)
SELECT
  project.project_id,
  CONCAT('TL_DEMO_', project.project_id),
  '严重创伤救治演示时间轴',
  '演示院前预警、快速评估、复苏、决策转运和 SBAR 交接的完整时间轴组件效果。',
  'DRAFT',
  JSON_OBJECT(
    'stages', JSON_ARRAY(
      JSON_OBJECT(
        'stageId', 'stage_pre_handoff',
        'stageName', '院前预警与交接',
        'color', '#0F5F8C',
        'durationLabel', '5-10 min',
        'minMinutes', 5,
        'maxMinutes', 10,
        'sortOrder', 1,
        'nodes', JSON_ARRAY(
          JSON_OBJECT('nodeId', 'node_atmist', 'nodeCode', 'ATMIST', 'nodeName', '创伤预警 ATMIST', 'description', '伤者年龄、受伤时间、机制、部位、症状与院前处置', 'sortOrder', 1),
          JSON_OBJECT('nodeId', 'node_team_activation', 'nodeCode', 'TEAM', 'nodeName', '创伤团队启动', 'description', '按预警等级通知创伤团队成员', 'sortOrder', 2),
          JSON_OBJECT('nodeId', 'node_protection', 'nodeCode', 'PPE', 'nodeName', '标准防护准备', 'description', '完成个人防护、抢救物资与空间准备', 'sortOrder', 3),
          JSON_OBJECT('nodeId', 'node_handoff', 'nodeCode', 'HANDOFF', 'nodeName', '院前院内交接', 'description', '接收院前信息并明确首要风险', 'sortOrder', 4)
        )
      ),
      JSON_OBJECT(
        'stageId', 'stage_primary_control',
        'stageName', '快速评估与止血',
        'color', '#D92D20',
        'durationLabel', '0-5 min',
        'minMinutes', 0,
        'maxMinutes', 5,
        'sortOrder', 2,
        'nodes', JSON_ARRAY(
          JSON_OBJECT('nodeId', 'node_rapid_assessment', 'nodeCode', 'RAPID', 'nodeName', '快速评估意识、气道、脉搏与出血', 'description', '第一眼识别危及生命的问题', 'sortOrder', 1),
          JSON_OBJECT('nodeId', 'node_external_bleeding', 'nodeCode', 'BLEED', 'nodeName', '控制外出血', 'description', '直接压迫、止血带或填塞控制明显出血', 'sortOrder', 2),
          JSON_OBJECT('nodeId', 'node_cervical', 'nodeCode', 'C-SPINE', 'nodeName', '颈椎保护', 'description', '维持颈椎中立位并完成固定', 'sortOrder', 3),
          JSON_OBJECT('nodeId', 'node_pelvic', 'nodeCode', 'PELVIS', 'nodeName', '骨盆带固定', 'description', '疑似不稳定骨盆损伤时尽早固定', 'sortOrder', 4)
        )
      ),
      JSON_OBJECT(
        'stageId', 'stage_resuscitation',
        'stageName', '初次评估与复苏',
        'color', '#32135F',
        'durationLabel', '15-60 min',
        'minMinutes', 15,
        'maxMinutes', 60,
        'sortOrder', 3,
        'nodes', JSON_ARRAY(
          JSON_OBJECT('nodeId', 'node_abcde', 'nodeCode', 'ABCDE', 'nodeName', '初次评估 ABCDE', 'description', '依次完成气道、呼吸、循环、神经和暴露评估', 'sortOrder', 1),
          JSON_OBJECT('nodeId', 'node_airway', 'nodeCode', 'AIRWAY', 'nodeName', '安全气道、通气与氧疗', 'description', '建立或维持气道并确保有效氧合', 'sortOrder', 2),
          JSON_OBJECT('nodeId', 'node_access', 'nodeCode', 'IV/IO', 'nodeName', '建立静脉或骨髓通路', 'description', '尽快建立可靠的复苏通路', 'sortOrder', 3),
          JSON_OBJECT('nodeId', 'node_transfusion', 'nodeCode', 'MTP', 'nodeName', '输液与血制品', 'description', '按损伤控制复苏策略补充容量与血制品', 'sortOrder', 4),
          JSON_OBJECT('nodeId', 'node_fast', 'nodeCode', 'E-FAST', 'nodeName', '床旁超声', 'description', '快速识别胸腹腔积液和心包积液', 'sortOrder', 5),
          JSON_OBJECT('nodeId', 'node_ample', 'nodeCode', 'AMPLE', 'nodeName', '详细病史 AMPLE', 'description', '过敏、用药、既往史、末次进食和受伤环境', 'sortOrder', 6)
        )
      ),
      JSON_OBJECT(
        'stageId', 'stage_decision',
        'stageName', '决策与转运',
        'color', '#6D28D9',
        'durationLabel', '15-60 min',
        'minMinutes', 15,
        'maxMinutes', 60,
        'sortOrder', 4,
        'nodes', JSON_ARRAY(
          JSON_OBJECT('nodeId', 'node_ct', 'nodeCode', 'CT', 'nodeName', 'CT 检查', 'description', '生命体征允许时完成关键部位影像', 'sortOrder', 1),
          JSON_OBJECT('nodeId', 'node_mdt', 'nodeCode', 'MDT', 'nodeName', '多学科联合决策', 'description', '创伤团队共同确定最终处置路径', 'sortOrder', 2),
          JSON_OBJECT('nodeId', 'node_or_time', 'nodeCode', 'OR ETA', 'nodeName', '手术时间提前确认', 'description', '明确手术间、团队和预计到达时间', 'sortOrder', 3),
          JSON_OBJECT('nodeId', 'node_ir_time', 'nodeCode', 'IR ETA', 'nodeName', '介入时间提前确认', 'description', '明确介入团队和预计到达时间', 'sortOrder', 4),
          JSON_OBJECT('nodeId', 'node_admission', 'nodeCode', 'ADMIT', 'nodeName', '办理入院时间提前', 'description', '同步床位和住院流程，减少急诊滞留', 'sortOrder', 5)
        )
      ),
      JSON_OBJECT(
        'stageId', 'stage_review',
        'stageName', '交接与复盘',
        'color', '#0F7280',
        'durationLabel', '5-10 min',
        'minMinutes', 5,
        'maxMinutes', 10,
        'sortOrder', 5,
        'nodes', JSON_ARRAY(
          JSON_OBJECT('nodeId', 'node_human_care', 'nodeCode', 'CARE', 'nodeName', '人文关怀', 'description', '持续沟通并关注患者与家属需求', 'sortOrder', 1),
          JSON_OBJECT('nodeId', 'node_escort', 'nodeCode', 'ESCORT', 'nodeName', '医护同送', 'description', '由具备处置能力的医护共同转运', 'sortOrder', 2),
          JSON_OBJECT('nodeId', 'node_sbar', 'nodeCode', 'SBAR', 'nodeName', 'SBAR 交接', 'description', '按现状、背景、评估和建议完成闭环交接', 'sortOrder', 3)
        )
      )
    )
  ),
  1,
  0,
  0
FROM projects AS project
WHERE project.enabled = 1
  AND NOT EXISTS (
    SELECT 1
    FROM timeline_definitions AS existing
    WHERE existing.project_id = project.project_id
      AND existing.timeline_code = CONCAT('TL_DEMO_', project.project_id)
  );

-- +goose Down

DELETE FROM timeline_definitions
WHERE timeline_code = CONCAT('TL_DEMO_', project_id)
  AND timeline_name = '严重创伤救治演示时间轴'
  AND created_by = 0;
