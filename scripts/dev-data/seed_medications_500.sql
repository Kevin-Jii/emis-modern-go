-- 文件名称：seed_medications_500.sql
-- 功能说明：提供相关500相关的开发或测试数据脚本。
-- Git 用户：Sigma <jeckwell@126.com>
-- 记录时间：2026-07-29 03:22:48 +0800

-- 药品管理测试数据：500 条
-- 默认导入项目 1；如需导入其他项目，只修改下面这一行。
SET @medication_project_id := 1;

INSERT INTO medications (
  project_id,
  drug_code,
  drug_name,
  generic_name,
  pinyin_code,
  specification,
  dosage_form,
  unit,
  manufacturer,
  approval_number,
  category,
  status,
  remark
)
SELECT
  @medication_project_id,
  CONCAT('DEMO-MED-', LPAD(numbers.seq, 4, '0')),
  CASE MOD(numbers.seq - 1, 20)
    WHEN 0 THEN '阿莫西林'
    WHEN 1 THEN '头孢克洛'
    WHEN 2 THEN '头孢呋辛'
    WHEN 3 THEN '左氧氟沙星'
    WHEN 4 THEN '阿奇霉素'
    WHEN 5 THEN '甲硝唑'
    WHEN 6 THEN '布洛芬'
    WHEN 7 THEN '对乙酰氨基酚'
    WHEN 8 THEN '氯雷他定'
    WHEN 9 THEN '奥美拉唑'
    WHEN 10 THEN '蒙脱石散'
    WHEN 11 THEN '多潘立酮'
    WHEN 12 THEN '二甲双胍'
    WHEN 13 THEN '硝苯地平'
    WHEN 14 THEN '氨氯地平'
    WHEN 15 THEN '缬沙坦'
    WHEN 16 THEN '阿托伐他汀'
    WHEN 17 THEN '氯化钠'
    WHEN 18 THEN '葡萄糖'
    ELSE '维生素C'
  END,
  CASE MOD(numbers.seq - 1, 20)
    WHEN 0 THEN '阿莫西林'
    WHEN 1 THEN '头孢克洛'
    WHEN 2 THEN '头孢呋辛酯'
    WHEN 3 THEN '左氧氟沙星'
    WHEN 4 THEN '阿奇霉素'
    WHEN 5 THEN '甲硝唑'
    WHEN 6 THEN '布洛芬'
    WHEN 7 THEN '对乙酰氨基酚'
    WHEN 8 THEN '氯雷他定'
    WHEN 9 THEN '奥美拉唑'
    WHEN 10 THEN '蒙脱石'
    WHEN 11 THEN '多潘立酮'
    WHEN 12 THEN '盐酸二甲双胍'
    WHEN 13 THEN '硝苯地平'
    WHEN 14 THEN '苯磺酸氨氯地平'
    WHEN 15 THEN '缬沙坦'
    WHEN 16 THEN '阿托伐他汀钙'
    WHEN 17 THEN '氯化钠'
    WHEN 18 THEN '葡萄糖'
    ELSE '维生素C'
  END,
  CASE MOD(numbers.seq - 1, 20)
    WHEN 0 THEN 'AMXL'
    WHEN 1 THEN 'TBKL'
    WHEN 2 THEN 'TBFX'
    WHEN 3 THEN 'ZYFSSX'
    WHEN 4 THEN 'AQMS'
    WHEN 5 THEN 'JXZ'
    WHEN 6 THEN 'BLF'
    WHEN 7 THEN 'DYXAJF'
    WHEN 8 THEN 'LLTD'
    WHEN 9 THEN 'AMLAZ'
    WHEN 10 THEN 'MTSS'
    WHEN 11 THEN 'DPLT'
    WHEN 12 THEN 'JSG'
    WHEN 13 THEN 'XBDP'
    WHEN 14 THEN 'ALDP'
    WHEN 15 THEN 'XST'
    WHEN 16 THEN 'ATFTT'
    WHEN 17 THEN 'LHN'
    WHEN 18 THEN 'PTT'
    ELSE 'WSSC'
  END,
  CASE MOD(FLOOR((numbers.seq - 1) / 20), 5)
    WHEN 0 THEN '0.1g'
    WHEN 1 THEN '0.25g'
    WHEN 2 THEN '0.5g'
    WHEN 3 THEN '5mg'
    ELSE '10mg'
  END,
  CASE MOD(FLOOR((numbers.seq - 1) / 100), 5)
    WHEN 0 THEN '片剂'
    WHEN 1 THEN '胶囊剂'
    WHEN 2 THEN '颗粒剂'
    WHEN 3 THEN '注射液'
    ELSE '口服液'
  END,
  CASE MOD(FLOOR((numbers.seq - 1) / 100), 5)
    WHEN 0 THEN '盒'
    WHEN 1 THEN '盒'
    WHEN 2 THEN '袋'
    WHEN 3 THEN '支'
    ELSE '瓶'
  END,
  CASE MOD(numbers.seq - 1, 10)
    WHEN 0 THEN '华东医药股份有限公司'
    WHEN 1 THEN '石药集团有限公司'
    WHEN 2 THEN '齐鲁制药有限公司'
    WHEN 3 THEN '扬子江药业集团有限公司'
    WHEN 4 THEN '国药集团工业有限公司'
    WHEN 5 THEN '上海医药集团股份有限公司'
    WHEN 6 THEN '江苏恒瑞医药股份有限公司'
    WHEN 7 THEN '广州白云山制药股份有限公司'
    WHEN 8 THEN '浙江医药股份有限公司'
    ELSE '北京双鹭药业股份有限公司'
  END,
  CONCAT('国药准字H', LPAD(10000000 + numbers.seq, 8, '0')),
  CASE
    WHEN MOD(numbers.seq - 1, 20) BETWEEN 0 AND 5 THEN '抗感染药'
    WHEN MOD(numbers.seq - 1, 20) BETWEEN 6 AND 7 THEN '解热镇痛药'
    WHEN MOD(numbers.seq - 1, 20) = 8 THEN '抗过敏药'
    WHEN MOD(numbers.seq - 1, 20) BETWEEN 9 AND 11 THEN '消化系统用药'
    WHEN MOD(numbers.seq - 1, 20) = 12 THEN '降糖药'
    WHEN MOD(numbers.seq - 1, 20) BETWEEN 13 AND 15 THEN '心血管用药'
    WHEN MOD(numbers.seq - 1, 20) = 16 THEN '调脂药'
    WHEN MOD(numbers.seq - 1, 20) BETWEEN 17 AND 18 THEN '输液及电解质'
    ELSE '维生素类'
  END,
  CASE WHEN MOD(numbers.seq, 25) = 0 THEN '1' ELSE '0' END,
  CONCAT('药品管理测试数据，第 ', numbers.seq, ' 条')
FROM (
  SELECT ones.n + tens.n * 10 + hundreds.n * 100 + 1 AS seq
  FROM (
    SELECT 0 AS n UNION ALL SELECT 1 UNION ALL SELECT 2 UNION ALL SELECT 3 UNION ALL SELECT 4
    UNION ALL SELECT 5 UNION ALL SELECT 6 UNION ALL SELECT 7 UNION ALL SELECT 8 UNION ALL SELECT 9
  ) AS ones
  CROSS JOIN (
    SELECT 0 AS n UNION ALL SELECT 1 UNION ALL SELECT 2 UNION ALL SELECT 3 UNION ALL SELECT 4
    UNION ALL SELECT 5 UNION ALL SELECT 6 UNION ALL SELECT 7 UNION ALL SELECT 8 UNION ALL SELECT 9
  ) AS tens
  CROSS JOIN (
    SELECT 0 AS n UNION ALL SELECT 1 UNION ALL SELECT 2 UNION ALL SELECT 3 UNION ALL SELECT 4
  ) AS hundreds
) AS numbers
ORDER BY numbers.seq
ON DUPLICATE KEY UPDATE
  drug_name=VALUES(drug_name),
  generic_name=VALUES(generic_name),
  pinyin_code=VALUES(pinyin_code),
  specification=VALUES(specification),
  dosage_form=VALUES(dosage_form),
  unit=VALUES(unit),
  manufacturer=VALUES(manufacturer),
  approval_number=VALUES(approval_number),
  category=VALUES(category),
  status=VALUES(status),
  remark=VALUES(remark);

SELECT
  project_id,
  COUNT(*) AS imported_count,
  SUM(status = '0') AS enabled_count,
  SUM(status = '1') AS disabled_count
FROM medications
WHERE project_id = @medication_project_id
  AND drug_code LIKE 'DEMO-MED-%'
GROUP BY project_id;

-- 如需删除本脚本生成的数据，取消下面一行的注释后执行：
-- DELETE FROM medications WHERE project_id = @medication_project_id AND drug_code LIKE 'DEMO-MED-%';
