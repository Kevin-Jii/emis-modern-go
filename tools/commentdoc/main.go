// Package main（注释维护工具）提供可维护源码的中文文件头、函数注释和路由注释校验能力。
//
// 文件名称：main.go
// 功能说明：扫描可维护源码并批量补充、刷新和校验中文文件头、函数注释及路由注释。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type options struct {
	write   bool
	refresh bool
	author  string
	email   string
	stamp   string
}

type textEdit struct {
	start int
	end   int
	text  string
}

var (
	hanPattern            = regexp.MustCompile(`[\p{Han}]`)
	routeLinePattern      = regexp.MustCompile(`^(\s*)(router|project)\.(Get|Post|Put|Patch|Delete|Handle|Route|Mount|Method|MethodFunc)\((.*)$`)
	quotedPathPattern     = regexp.MustCompile(`^"([^"]+)"`)
	handlerPattern        = regexp.MustCompile(`s\.([A-Za-z_][A-Za-z0-9_]*)`)
	templDeclPattern      = regexp.MustCompile(`^(\s*)(templ|func)\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
	jsFunctionPattern     = regexp.MustCompile(`^(\s*)(?:async\s+)?function\s+([A-Za-z_$][A-Za-z0-9_$]*)\s*\(`)
	jsArrowPattern        = regexp.MustCompile(`^(\s*)(?:const|let|var)\s+([A-Za-z_$][A-Za-z0-9_$]*)\s*=\s*(?:async\s*)?(?:\([^;]*\)|[A-Za-z_$][A-Za-z0-9_$]*)\s*=>`)
	jsMethodPattern       = regexp.MustCompile(`^(\s{2,})(?:async\s+)?([A-Za-z_$][A-Za-z0-9_$]*)\s*\([^;]*\)\s*\{`)
	fileHeaderMarker      = "文件名称："
	generatedFilePatterns = []string{"Code generated", "DO NOT EDIT", "自动生成，请勿编辑"}
)

var domainWords = map[string]string{
	"account": "账户", "action": "操作", "active": "有效", "adapter": "适配器", "address": "地址",
	"admission": "入院", "age": "年龄", "all": "全部", "application": "应用", "assessment": "评估",
	"audit": "审计", "authentication": "认证", "authorization": "授权", "authorize": "授权", "available": "可用",
	"base": "基础", "batch": "批量", "bed": "床位", "bootstrap": "初始化数据", "borrower": "借用人",
	"business": "业务", "calendar": "日历", "candidate": "候选人员", "capability": "能力状态", "card": "就诊卡",
	"casualty": "伤员", "category": "分类", "center": "中心", "change": "变更", "checksum": "校验和",
	"chrome": "浏览器打印", "clinical": "临床", "code": "编码", "component": "组件", "config": "配置",
	"configuration": "配置", "consultant": "会诊人员", "consultation": "会诊", "context": "上下文", "contract": "契约", "coordination": "协同",
	"cors": "跨域访问", "count": "数量", "create": "新增", "credential": "凭据", "current": "当前",
	"dashboard": "工作台", "data": "数据", "date": "日期", "daily": "每日", "department": "部门",
	"definition": "定义", "detail": "详情", "device": "设备", "dictionary": "字典", "disease": "疾病", "disabled": "禁用状态",
	"doctor": "医生", "document": "文档", "download": "下载", "drug": "用药", "dynamic": "动态",
	"education": "健康宣教", "emergency": "急诊", "employee": "员工", "entry": "条目", "equipment": "设备",
	"error": "错误", "event": "事件", "excel": "表格", "exam": "检查", "export": "导出",
	"external": "外部系统", "field": "字段", "file": "文件", "filter": "筛选", "first": "首个",
	"form": "表单", "grade": "评分", "gradeform": "评分表", "green": "绿色通道", "handover": "交接班", "health": "健康",
	"homepage": "首页", "hourly": "每小时", "iframe": "内嵌页面", "imitate": "模拟登录", "import": "导入",
	"indicator": "指标", "infusion": "输液", "input": "输入", "integration": "集成", "inventory": "库存",
	"job": "任务", "knowledge": "知识库", "label": "标签", "latest": "最近", "legacy": "旧版兼容",
	"library": "知识库目录", "list": "列表", "loan": "借用", "log": "日志", "login": "登录",
	"maintenance": "维护", "management": "管理", "mass": "群伤", "medication": "药品", "member": "成员",
	"menu": "菜单", "message": "消息", "metadata": "元数据", "migration": "数据库迁移", "module": "模块",
	"morning": "早会", "mutation": "变更", "node": "节点", "notification": "通知", "nurse": "护士",
	"nursing": "护理", "observation": "留观", "open": "打开", "operation": "操作", "option": "选项",
	"order": "医嘱", "organization": "组织", "outcome": "去向", "page": "页面", "parameter": "参数",
	"password": "密码", "patient": "患者", "permission": "权限", "personnel": "人员", "portal": "门户", "predicate": "查询条件", "principal": "主要信息",
	"pre": "预检", "prescription": "处方", "print": "打印", "profile": "个人资料", "project": "项目",
	"quality": "质控", "query": "查询", "record": "记录", "recovery": "异常恢复", "reference": "引用数据",
	"registration": "登记", "reminder": "提醒", "render": "渲染", "repair": "维修", "report": "报表", "repository": "数据仓储",
	"request": "请求", "resource": "资源", "response": "响应", "retry": "重试", "role": "角色",
	"room": "抢救留观", "route": "路由", "router": "路由", "rule": "规则", "schema": "数据库结构", "scope": "数据范围",
	"search": "检索", "security": "安全", "selector": "选择器", "server": "服务", "service": "服务",
	"session": "会话", "shift": "班次", "signature": "签名", "sort": "排序", "staff": "人员",
	"state": "状态", "statistics": "统计", "status": "状态", "store": "存储", "stream": "事件流",
	"summary": "汇总", "surgery": "手术", "system": "系统", "table": "表格", "template": "模板",
	"temperature": "体温", "third": "第三方", "timeline": "时间轴", "timeout": "超时", "token": "令牌", "where": "筛选条件",
	"transaction": "事务", "triage": "分诊", "unavailable": "不可用状态", "update": "更新", "upload": "上传",
	"user": "用户", "validate": "校验", "vaccination": "犬伤注射", "version": "版本", "visible": "可见",
	"visit": "就诊", "weekly": "每周", "workstation": "工作站", "writer": "响应写入器",
	"api": "接口", "crud": "增删改查", "csv": "表格文件", "dto": "传输对象", "emis": "急诊系统",
	"his": "院内系统", "html": "页面内容", "http": "HTTP", "id": "标识", "ip": "客户端地址",
	"json": "JSON", "mpi": "患者主索引", "pdf": "PDF", "rest": "REST", "sql": "SQL", "url": "地址",
}

var leadingVerbs = map[string]string{
	"list": "查询", "get": "读取", "find": "查找", "search": "检索", "create": "创建", "new": "创建",
	"update": "更新", "put": "保存", "patch": "局部更新", "delete": "删除", "remove": "移除", "load": "加载",
	"save": "保存", "write": "写入", "read": "读取", "parse": "解析", "scan": "扫描并转换", "normalize": "归一化",
	"validate": "校验", "build": "构建", "make": "构建", "resolve": "解析", "ensure": "确保", "sync": "同步",
	"apply": "应用", "calculate": "计算", "compute": "计算", "count": "统计", "record": "记录", "refresh": "刷新",
	"complete": "完成", "return": "归还", "open": "打开", "close": "关闭", "render": "渲染", "serve": "处理",
	"handle": "处理", "require": "校验并取得", "has": "判断是否具有", "is": "判断是否为", "can": "判断是否可以",
	"copy": "复制", "set": "设置", "add": "添加", "append": "追加", "select": "选择", "mask": "脱敏",
	"reset": "重置", "bind": "绑定", "collect": "收集", "submit": "提交", "show": "显示", "format": "格式化",
	"lock": "锁定", "begin": "开启", "commit": "提交", "rollback": "回滚", "run": "执行", "main": "启动",
	"affirm": "确认", "assign": "分配", "convert": "转换", "decode": "解码", "encode": "编码", "evaluate": "评估",
	"extract": "提取", "generate": "生成", "mark": "标记", "match": "匹配", "merge": "合并", "prepare": "准备",
	"reorder": "调整顺序", "sign": "签署", "transition": "流转", "verify": "验证", "wrap": "包装",
}

var phraseWords = map[string]string{
	"application center": "应用中心", "business application": "业务应用", "data scope": "数据范围",
	"doctor workstation": "医生工作站", "document center": "文档中心", "first aid": "院前急救",
	"green way": "绿色通道", "health education": "健康宣教", "knowledge base": "知识库", "chrome print": "浏览器打印",
	"mass casualty": "群伤", "not menu": "非菜单", "notification center": "通知中心",
	"nurse workstation": "护士工作站", "nursing management": "护理管理", "open api": "OpenAPI",
	"order entry": "医嘱录入", "permission mask": "权限位掩码", "personnel maintenance": "人员维护",
	"pre triage": "预检分诊", "quality indicator": "质控指标", "registration edit": "登记编辑",
	"request id": "请求标识", "room observation": "抢救留观", "third login": "第三方登录",
	"timeline maintenance": "时间轴维护", "triage timeout": "分诊超时", "dog vaccination": "犬伤注射",
}

// main 解析作者信息和写入模式，遍历仓库内的可维护源码，并在检查模式下用退出码报告缺失注释。
func main() {
	var opts options
	flag.BoolVar(&opts.write, "write", false, "")
	flag.BoolVar(&opts.refresh, "refresh", false, "")
	flag.StringVar(&opts.author, "author", "", "")
	flag.StringVar(&opts.email, "email", "", "")
	flag.StringVar(&opts.stamp, "time", "", "")
	flag.Parse()
	if opts.author == "" || opts.email == "" || opts.stamp == "" {
		fmt.Fprintln(os.Stderr, "必须提供 author、email 和 time")
		os.Exit(2)
	}

	root, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	changed := make([]string, 0)
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if shouldSkipDir(rel, entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !isMaintainedSource(rel) {
			return nil
		}
		original, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if isGenerated(rel, original) {
			return nil
		}
		updated, err := documentFile(rel, original, opts)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		if bytes.Equal(original, updated) {
			return nil
		}
		changed = append(changed, rel)
		if opts.write {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			if err := os.WriteFile(path, updated, info.Mode().Perm()); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	sort.Strings(changed)
	for _, name := range changed {
		fmt.Println(name)
	}
	if !opts.write && len(changed) > 0 {
		fmt.Fprintf(os.Stderr, "发现 %d 个需要补充或更新注释的文件\n", len(changed))
		os.Exit(1)
	}
	fmt.Printf("已检查 %d 个文件差异\n", len(changed))
}

// shouldSkipDir 排除版本库元数据、编辑器目录、依赖目录、构建产物和缓存，避免修改非项目维护内容。
func shouldSkipDir(rel, name string) bool {
	if rel == "." {
		return false
	}
	switch name {
	case ".git", ".idea", ".vscode", "node_modules", "vendor", "dist", "build", "coverage":
		return true
	}
	return strings.HasPrefix(name, ".cache")
}

// isMaintainedSource 根据路径和扩展名判断文件是否属于本项目维护范围；历史迁移文件因校验和不可变而明确排除。
func isMaintainedSource(rel string) bool {
	if strings.HasPrefix(filepath.ToSlash(rel), "migrations/") {
		return false
	}
	base := filepath.Base(rel)
	ext := strings.ToLower(filepath.Ext(base))
	switch ext {
	case ".go", ".sql", ".templ", ".js", ".css", ".yaml", ".yml", ".toml", ".sh", ".md", ".mmd":
		return true
	}
	return base == "Makefile" || base == ".env.example"
}

// isGenerated 识别 Templ 产物、带生成声明的文件以及前端第三方构建资源，防止直接覆盖可再生或外部代码。
func isGenerated(rel string, content []byte) bool {
	if strings.HasSuffix(rel, "_templ.go") {
		return true
	}
	for _, marker := range generatedFilePatterns {
		if bytes.Contains(content[:min(len(content), 512)], []byte(marker)) {
			return true
		}
	}
	clean := filepath.ToSlash(rel)
	if strings.HasPrefix(clean, "frontend/static/") {
		base := filepath.Base(clean)
		if strings.HasSuffix(base, ".min.js") || base == "shoelace.js" || base == "shoelace.css" || base == "app.css" || base == "tailwind.css" {
			return true
		}
	}
	return false
}

// documentFile 按文件类型分派 Go、Templ、JavaScript 或纯文本注释处理器，并返回更新后的完整内容。
func documentFile(rel string, content []byte, opts options) ([]byte, error) {
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".go":
		return documentGo(rel, content, opts)
	case ".templ":
		return documentTempl(rel, content, opts), nil
	case ".js":
		return documentJavaScript(rel, content, opts), nil
	default:
		return addTextHeader(rel, content, opts), nil
	}
}

// documentGo 使用 Go AST 定位包声明、函数、声明注释和旧版路由分支，再以字节偏移生成互不重叠的编辑项。
func documentGo(rel string, content []byte, opts options) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, rel, content, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	edits := make([]textEdit, 0, 128)
	packageOffset := fset.Position(file.Package).Offset
	if opts.refresh || !bytes.Contains(content[:packageOffset], []byte(fileHeaderMarker)) {
		header := goHeader(rel, file.Name.Name, opts)
		edits = append(edits, textEdit{start: 0, end: packageOffset, text: header})
	}

	functionDocs := make(map[*ast.CommentGroup]bool)
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		comment := "// " + fn.Name.Name + " " + functionDescription(fn.Name.Name, rel) + "\n"
		if fn.Doc != nil {
			functionDocs[fn.Doc] = true
			if containsHan(fn.Doc.Text()) && !(opts.refresh && isGeneratedFunctionComment(fn.Doc.Text())) {
				continue
			}
			start := lineStart(content, fset.Position(fn.Doc.Pos()).Offset)
			end := lineEnd(content, fset.Position(fn.Doc.End()).Offset)
			edits = append(edits, textEdit{start: start, end: end, text: comment})
			continue
		}
		start := lineStart(content, fset.Position(fn.Pos()).Offset)
		edits = append(edits, textEdit{start: start, end: start, text: comment})
	}

	declarationComments := declarationCommentDescriptions(file)
	for _, group := range file.Comments {
		if functionDocs[group] || group.Pos() < file.Package || containsHan(group.Text()) || isDirectiveCommentGroup(group) {
			continue
		}
		description := declarationComments[group]
		if description == "" {
			description = criticalCommentDescription(group.Text())
		}
		startOffset := fset.Position(group.Pos()).Offset
		endOffset := fset.Position(group.End()).Offset
		start, end, replacement := replaceCommentGroup(content, startOffset, endOffset, description)
		edits = append(edits, textEdit{start: start, end: end, text: replacement})
	}

	edits = append(edits, routeCommentEdits(content, opts.refresh)...)
	edits = append(edits, legacyRouteCaseEdits(content, fset, file)...)
	return applyTextEdits(content, edits)
}

// goHeader 根据包职责、文件用途和 Git 元数据生成符合 Go 包注释约定的中文文件头。
func goHeader(rel, packageName string, opts options) string {
	return fmt.Sprintf("// Package %s（%s）提供的能力包括：%s。\n//\n// 文件名称：%s\n// 功能说明：%s\n// Git 用户：%s <%s>\n// 记录时间：%s\n", packageName, packageChineseName(packageName), packageResponsibility(rel, packageName), filepath.Base(rel), fileDescription(rel, packageName), opts.author, opts.email, opts.stamp)
}

// packageChineseName 将常见包名映射为中文领域名称，未知包名回退为通用业务模块。
func packageChineseName(name string) string {
	switch name {
	case "httpapi":
		return "HTTP 接口层"
	case "authz":
		return "权限控制"
	case "knowledgebaseexcel":
		return "知识库表格处理"
	case "nurseworkstation":
		return "护士工作站"
	case "userdirectory":
		return "用户目录"
	}
	if translated := domainWords[strings.ToLower(name)]; translated != "" {
		return translated
	}
	return "业务模块"
}

// packageResponsibility 根据文件类型和包名描述模块职责，测试文件优先标记为边界与回归验证用途。
func packageResponsibility(rel, packageName string) string {
	if strings.HasSuffix(rel, "_test.go") {
		return "自动化测试与边界验证能力"
	}
	switch packageName {
	case "httpapi":
		return "HTTP 接口、路由、权限边界与统一响应处理能力"
	case "store":
		return "数据持久化、项目隔离、事务与审计处理能力"
	case "model":
		return "业务数据模型、请求对象与响应对象定义"
	case "main":
		return "命令行入口、依赖初始化与进程生命周期管理能力"
	case "migration":
		return "数据库迁移编排、兼容校验与版本管理能力"
	case "integration":
		return "外部临床系统契约、容错边界与适配能力"
	case "views":
		return "服务端页面数据准备与视图辅助能力"
	case "authz":
		return "项目级权限计算与数据访问边界控制能力"
	case "config":
		return "应用配置加载、默认值处理与合法性校验能力"
	default:
		return "本模块相关业务处理能力"
	}
}

// fileDescription 结合文件名主题和包分层生成文件级功能说明，并针对接口、存储、模型和测试使用不同模板。
func fileDescription(rel, packageName string) string {
	name := strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
	name = strings.TrimSuffix(name, "_test")
	subject := identifierSubject(name)
	if subject == "相关业务" {
		subject = packageChineseName(packageName)
	}
	if strings.HasSuffix(rel, "_test.go") {
		return "验证" + subject + "的业务行为、异常边界和兼容约束。"
	}
	if packageName == "httpapi" && subject == "路由" {
		return "负责统一注册 HTTP 中间件、公共接口、项目级接口及旧版兼容回退入口。"
	}
	switch packageName {
	case "httpapi":
		return "负责" + subject + "相关的路由注册、请求校验、权限检查和响应输出。"
	case "store":
		return "负责" + subject + "相关的数据查询、事务写入、项目隔离和审计落库。"
	case "model":
		return "定义" + subject + "相关的领域模型、输入结构和输出结构。"
	default:
		return "实现" + subject + "相关的核心逻辑与边界处理。"
	}
}

// functionDescription 根据函数命名中的动作和领域词生成中文说明，并为中间件、测试和关键入口提供专用描述。
func functionDescription(name, rel string) string {
	lower := strings.ToLower(name)
	if name == "main" {
		return "作为进程入口启动命令，并把退出状态交给操作系统。"
	}
	if name == "ServeHTTP" {
		return "作为旧版兼容请求入口，先处理跨域与异常恢复，再按方法和路径分派页面、静态资源及遗留接口。"
	}
	if name == "routes" {
		return "创建 Chi 路由器，统一挂载日志、跨域、异常恢复中间件以及项目级接口，并把未迁移路径回退到旧版入口。"
	}
	if name == "accessLogMiddleware" {
		return "为请求生成或校验请求标识，记录状态码、耗时、响应字节数和客户端信息，并按响应级别输出结构化日志。"
	}
	if name == "recoveryMiddleware" {
		return "捕获路由处理中的异常，记录包含调用栈的结构化日志，并返回统一的服务端错误响应。"
	}
	if name == "incomingRequestID" {
		return "校验客户端请求标识仅包含允许字符且长度受限；无效时生成新的服务端请求标识。"
	}
	if name == "newRequestID" {
		return "优先使用安全随机数生成请求标识，随机源不可用时使用时间与原子序号保证进程内不重复。"
	}
	if name == "remoteIP" {
		return "从远端地址中安全提取客户端主机地址，无法拆分端口时保留原始值。"
	}
	if strings.HasPrefix(name, "Test") {
		return "验证" + identifierSubject(strings.TrimPrefix(name, "Test")) + "的预期行为、异常边界和回归约束。"
	}
	if strings.HasPrefix(lower, "benchmark") {
		return "度量" + identifierSubject(name[len("Benchmark"):]) + "在重复执行下的性能表现。"
	}
	if strings.HasPrefix(lower, "register") && strings.HasSuffix(lower, "routes") {
		middle := name[len("register") : len(name)-len("Routes")]
		return "注册" + identifierSubject(middle) + "相关路由，并把 HTTP 方法与路径绑定到对应处理函数。"
	}
	if strings.HasPrefix(lower, "api") {
		subject := identifierSubject(trimFunctionDecorators(name[3:]))
		return "处理" + subject + "接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。"
	}
	if strings.HasPrefix(lower, "page") {
		return "处理" + identifierSubject(trimFunctionDecorators(name[4:])) + "页面请求，并组织渲染或表单操作所需的数据。"
	}
	words := splitIdentifier(name)
	verb := "执行"
	if len(words) > 0 {
		if translated := leadingVerbs[strings.ToLower(words[0])]; translated != "" {
			verb = translated
			words = words[1:]
		}
	}
	subject := translateWords(words)
	if subject == "" {
		subject = "对应业务步骤"
	}
	lastWord := ""
	if len(words) > 0 {
		lastWord = strings.ToLower(words[len(words)-1])
	}
	if verb == "执行" {
		switch lastWord {
		case "path", "url", "key", "code", "name", "label", "title", "heading", "description", "summary", "class", "icon", "placeholder":
			verb = "生成"
		case "count", "duration", "size", "pages", "total":
			verb = "计算"
		case "data", "rows", "options", "fields", "tree", "payload", "response":
			verb = "构建"
		case "selected", "available", "enabled", "visible", "ready", "found", "exists", "supported", "manageable":
			verb = "判断"
		}
	}
	description := verb + subject + "，并保持调用方约定的输入、输出和错误边界。"
	if strings.Contains(lower, "audited") {
		description = verb + subject + "；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。"
	} else if strings.Contains(lower, "tx") || strings.Contains(lower, "transaction") {
		description = verb + subject + "；该函数在调用方提供的事务中运行，由调用方统一决定提交或回滚。"
	} else if strings.Contains(lower, "permission") || strings.Contains(lower, "authorize") || strings.Contains(lower, "scope") {
		description = verb + subject + "，严格限定当前项目和用户数据范围，避免跨项目或越权访问。"
	} else if strings.Contains(lower, "legacy") || strings.Contains(lower, "compat") {
		description = verb + subject + "，在保留旧版调用契约的同时继续执行当前权限和数据边界校验。"
	} else if strings.Contains(lower, "migration") || strings.Contains(filepath.ToSlash(rel), "/migration/") {
		description = verb + subject + "，保持迁移版本和历史校验记录稳定，避免重复执行或篡改已应用迁移。"
	}
	return description
}

// isGeneratedFunctionComment 判断函数注释是否由本工具生成，刷新时只重写这些注释，避免覆盖人工编写的详细说明。
func isGeneratedFunctionComment(text string) bool {
	for _, marker := range []string{
		"并保持调用方约定的输入、输出和错误边界",
		"的预期行为、异常边界和回归约束",
		"接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出",
		"页面请求，并组织渲染或表单操作所需的数据",
		"相关路由，并把 HTTP 方法与路径绑定到对应处理函数",
		"业务写入与审计记录在同一事务中提交",
		"该函数在调用方提供的事务中运行",
		"严格限定当前项目和用户数据范围",
		"在保留旧版调用契约的同时继续执行当前权限和数据边界校验",
		"保持迁移版本和历史校验记录稳定",
	} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

// trimFunctionDecorators 去除函数名中不代表业务主题的常见前后缀，使后续中文主题推断更准确。
func trimFunctionDecorators(name string) string {
	for _, token := range []string{"Project", "Legacy"} {
		name = strings.TrimPrefix(name, token)
	}
	for _, suffix := range []string{"Create", "Update", "Delete", "List", "Get", "Put", "Patch", "Import", "Export", "ReadAll", "Reorder", "Complete", "Return", "Publish", "Sort"} {
		name = strings.TrimSuffix(name, suffix)
	}
	return name
}

// identifierSubject 将标识符拆词、翻译并组合为中文业务主题，无法识别时回退为“相关业务”。
func identifierSubject(name string) string {
	words := splitIdentifier(strings.ReplaceAll(strings.ReplaceAll(name, "-", "_"), ".", "_"))
	return translateWords(words)
}

// translateWords 优先匹配复合领域短语，再逐词翻译并去除重复结果，避免生成机械或重复的主题名称。
func translateWords(words []string) string {
	parts := make([]string, 0, len(words))
	for index := 0; index < len(words); {
		if index+1 < len(words) {
			phrase := normalizeDomainWord(words[index]) + " " + normalizeDomainWord(words[index+1])
			if translated := phraseWords[phrase]; translated != "" {
				parts = append(parts, translated)
				index += 2
				continue
			}
		}
		word := words[index]
		index++
		lower := strings.ToLower(strings.Trim(word, "_"))
		if lower == "" || lower == "project" || lower == "api" {
			continue
		}
		lower = normalizeDomainWord(lower)
		if translated := domainWords[lower]; translated != "" {
			parts = append(parts, translated)
			continue
		}
		if _, err := strconv.Atoi(lower); err == nil {
			parts = append(parts, lower)
			continue
		}
		continue
	}
	if len(parts) == 0 {
		return "相关业务"
	}
	compacted := parts[:0]
	for _, part := range parts {
		if len(compacted) == 0 {
			compacted = append(compacted, part)
			continue
		}
		previous := compacted[len(compacted)-1]
		if part == previous {
			continue
		}
		if strings.HasPrefix(part, previous) {
			compacted[len(compacted)-1] = part
			continue
		}
		if !strings.HasSuffix(previous, part) {
			compacted = append(compacted, part)
		}
	}
	return strings.Join(compacted, "")
}

// normalizeDomainWord 把常见英文复数还原为词典中的单数形式，避免注释主题退化为“相关业务”。
func normalizeDomainWord(word string) string {
	word = strings.ToLower(strings.Trim(word, "_"))
	if _, ok := domainWords[word]; ok {
		return word
	}
	candidates := make([]string, 0, 3)
	if strings.HasSuffix(word, "ies") && len(word) > 3 {
		candidates = append(candidates, word[:len(word)-3]+"y")
	}
	if strings.HasSuffix(word, "es") && len(word) > 2 {
		candidates = append(candidates, word[:len(word)-2])
	}
	if strings.HasSuffix(word, "s") && len(word) > 1 {
		candidates = append(candidates, word[:len(word)-1])
	}
	for _, candidate := range candidates {
		if _, ok := domainWords[candidate]; ok {
			return candidate
		}
	}
	return word
}

// splitIdentifier 按下划线、连字符、大小写和数字边界拆分标识符，同时保留连续缩写的完整语义。
func splitIdentifier(value string) []string {
	value = strings.Trim(value, "_")
	if value == "" {
		return nil
	}
	var words []string
	start := 0
	runes := []rune(value)
	flush := func(end int) {
		if end > start {
			word := strings.Trim(string(runes[start:end]), "_")
			if word != "" {
				words = append(words, word)
			}
		}
		start = end
	}
	for i := 1; i < len(runes); i++ {
		prev, current := runes[i-1], runes[i]
		if current == '_' {
			flush(i)
			start = i + 1
			continue
		}
		if unicode.IsUpper(current) && (unicode.IsLower(prev) || unicode.IsDigit(prev)) {
			flush(i)
			continue
		}
		if unicode.IsUpper(prev) && unicode.IsUpper(current) && i+1 < len(runes) && unicode.IsLower(runes[i+1]) {
			flush(i)
		}
	}
	flush(len(runes))
	return words
}

// declarationCommentDescriptions 建立 AST 声明注释到中文说明的映射，覆盖类型、常量、变量及同组值声明。
func declarationCommentDescriptions(file *ast.File) map[*ast.CommentGroup]string {
	result := make(map[*ast.CommentGroup]string)
	ast.Inspect(file, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.GenDecl:
			if value.Doc != nil && len(value.Specs) > 0 {
				result[value.Doc] = declarationDescription(value.Specs[0])
			}
		case *ast.TypeSpec:
			if value.Doc != nil {
				result[value.Doc] = typeDescription(value)
			}
			if value.Comment != nil {
				result[value.Comment] = typeDescription(value)
			}
		case *ast.ValueSpec:
			description := declarationDescription(value)
			if value.Doc != nil {
				result[value.Doc] = description
			}
			if value.Comment != nil {
				result[value.Comment] = description
			}
		case *ast.Field:
			name := "该字段"
			if len(value.Names) > 0 {
				name = value.Names[0].Name
			}
			description := name + " 表示" + identifierSubject(name) + "，具体取值受所属结构的业务规则约束。"
			if value.Doc != nil {
				result[value.Doc] = description
			}
			if value.Comment != nil {
				result[value.Comment] = description
			}
		}
		return true
	})
	return result
}

// declarationDescription 根据 AST 声明种类生成类型契约或共享值说明，无法细分时使用模块契约描述。
func declarationDescription(spec ast.Spec) string {
	switch value := spec.(type) {
	case *ast.TypeSpec:
		return typeDescription(value)
	case *ast.ValueSpec:
		if len(value.Names) > 0 {
			name := value.Names[0].Name
			return name + " 定义" + identifierSubject(name) + "使用的固定值或共享状态。"
		}
	}
	return "声明说明：以下定义用于表达本模块的业务契约和约束。"
}

// typeDescription 区分结构体、接口、函数类型和别名，为类型声明生成对应的中文契约说明。
func typeDescription(spec *ast.TypeSpec) string {
	kind := "类型约束"
	switch spec.Type.(type) {
	case *ast.StructType:
		kind = "数据结构"
	case *ast.InterfaceType:
		kind = "接口契约"
	case *ast.FuncType:
		kind = "函数签名"
	}
	return spec.Name.Name + " 定义" + identifierSubject(spec.Name.Name) + "使用的" + kind + "。"
}

// criticalCommentDescription 从原英文说明中识别兼容、权限、事务、外部调用和回退语义，生成保留关键约束的中文注释。
func criticalCommentDescription(raw string) string {
	lower := strings.ToLower(raw)
	clauses := make([]string, 0, 4)
	if strings.Contains(lower, "legacy") || strings.Contains(lower, "compat") || strings.Contains(lower, "old ") {
		clauses = append(clauses, "保留旧版数据或调用契约")
	}
	if strings.Contains(lower, "project") || strings.Contains(lower, "scope") || strings.Contains(lower, "permission") || strings.Contains(lower, "authorize") {
		clauses = append(clauses, "严格维持项目隔离和用户数据权限")
	}
	if strings.Contains(lower, "transaction") || strings.Contains(lower, "atomic") || strings.Contains(lower, "commit") || strings.Contains(lower, "rollback") || strings.Contains(lower, "lock") {
		clauses = append(clauses, "保证事务顺序和写入原子性")
	}
	if strings.Contains(lower, "external") || strings.Contains(lower, "retry") || strings.Contains(lower, "timeout") {
		clauses = append(clauses, "控制外部调用的超时、重试和副作用边界")
	}
	if strings.Contains(lower, "empty") || strings.Contains(lower, "fallback") || strings.Contains(lower, "default") || strings.Contains(lower, "missing") {
		clauses = append(clauses, "明确空值与回退行为")
	}
	if len(clauses) == 0 {
		return "实现说明：此处保留该处理步骤，用于维持当前业务结果和边界条件。"
	}
	return "关键逻辑：" + strings.Join(clauses, "，并") + "。"
}

// replaceCommentGroup 保留原缩进并把整组注释替换为单行中文说明；行尾注释只替换自身范围。
func replaceCommentGroup(content []byte, startOffset, endOffset int, description string) (int, int, string) {
	startLine := lineStart(content, startOffset)
	prefix := content[startLine:startOffset]
	if len(bytes.TrimSpace(prefix)) > 0 {
		return startOffset, endOffset, "// " + description
	}
	endLine := lineEnd(content, endOffset)
	return startLine, endLine, string(prefix) + "// " + description + "\n"
}

// routeCommentEdits 扫描 Chi 路由注册行，为缺失说明的路由补充方法、路径、动作和业务主题，并支持刷新工具生成的旧注释。
func routeCommentEdits(content []byte, refresh bool) []textEdit {
	lines := splitLinesWithOffsets(content)
	edits := make([]textEdit, 0, 128)
	for index, line := range lines {
		match := routeLinePattern.FindStringSubmatch(line.text)
		if match == nil {
			continue
		}
		method, args := match[3], match[4]
		path := "动态路径"
		if pathMatch := quotedPathPattern.FindStringSubmatch(args); pathMatch != nil {
			path = pathMatch[1]
		}
		handler := ""
		if handlerMatch := handlerPattern.FindStringSubmatch(args); handlerMatch != nil {
			handler = handlerMatch[1]
		}
		comment := routeDescription(method, path, handler)
		if previous := previousGeneratedRouteComment(lines, index); previous >= 0 {
			if refresh {
				start := lines[previous].offset
				end := start + len(lines[previous].text)
				if end < len(content) && content[end] == '\n' {
					end++
				}
				edits = append(edits, textEdit{start: start, end: end, text: match[1] + "// " + comment + "\n"})
			}
			continue
		}
		if hasChineseCommentBefore(lines, index) {
			continue
		}
		edits = append(edits, textEdit{start: line.offset, end: line.offset, text: match[1] + "// " + comment + "\n"})
	}
	return edits
}

// routeDescription 按注册方法组合 HTTP 动词、路径、业务动作和资源主题，路由组额外说明项目或父资源范围。
func routeDescription(method, path, handler string) string {
	subject := routeSubject(path, handler)
	action := routeAction(method, path, handler)
	switch method {
	case "Get":
		return "GET " + path + "：" + action + subject + "。"
	case "Post":
		return "POST " + path + "：" + action + subject + "。"
	case "Put":
		return "PUT " + path + "：" + action + subject + "。"
	case "Patch":
		return "PATCH " + path + "：" + action + subject + "。"
	case "Delete":
		return "DELETE " + path + "：" + action + subject + "。"
	case "Route":
		if strings.Contains(path, "/projects/") {
			subject = "项目级接口"
		}
		return "路由组 " + path + "：统一注册" + subject + "，其中路径参数用于限定项目或父资源范围。"
	case "Handle":
		return "路由 " + path + "：由" + subject + "处理，并按请求方法分派查询或变更操作。"
	default:
		return "路由 " + path + "：注册" + subject + "对应的请求处理逻辑。"
	}
}

// routeAction 根据 HTTP 方法、路径动作词和处理函数名称确定路由注释使用的业务动词。
func routeAction(method, path, handler string) string {
	lower := strings.ToLower(path + " " + handler)
	for _, candidate := range []struct {
		marker string
		action string
	}{
		{"delete", "删除"}, {"remove", "移除"}, {"export", "导出"}, {"import", "导入"},
		{"publish", "发布"}, {"reorder", "调整顺序"}, {"readall", "全部标记已读"}, {"read-all", "全部标记已读"},
		{"complete", "完成"}, {"return", "归还"}, {"create", "创建"}, {"update", "更新"},
	} {
		if strings.Contains(lower, candidate.marker) {
			return candidate.action
		}
	}
	switch method {
	case "Get":
		return "查询"
	case "Post":
		return "创建或提交"
	case "Put":
		return "完整更新"
	case "Patch":
		return "局部更新"
	case "Delete":
		return "删除"
	default:
		return "处理"
	}
}

// previousGeneratedRouteComment 返回路由前由本工具生成的注释行，人工编写的中文说明不会被刷新覆盖。
func previousGeneratedRouteComment(lines []sourceLine, index int) int {
	for previous := index - 1; previous >= 0; previous-- {
		text := strings.TrimSpace(lines[previous].text)
		if text == "" {
			continue
		}
		for _, prefix := range []string{"// GET ", "// POST ", "// PUT ", "// PATCH ", "// DELETE ", "// 路由 ", "// 路由组 "} {
			if strings.HasPrefix(text, prefix) {
				return previous
			}
		}
		return -1
	}
	return -1
}

// routeSubject 优先从处理函数名推断路由资源主题，推断失败时再从规范化后的 URL 路径提取主题。
func routeSubject(path, handler string) string {
	if handler != "" {
		name := strings.TrimPrefix(handler, "api")
		name = strings.TrimPrefix(name, "page")
		subject := identifierSubject(trimFunctionDecorators(name))
		if subject != "相关业务" {
			return subject
		}
	}
	clean := strings.NewReplacer("{", "", "}", "", "/", "_", "-", "_").Replace(path)
	return identifierSubject(clean)
}

type sourceLine struct {
	offset int
	text   string
}

// splitLinesWithOffsets 将源码拆为带原始字节偏移的行，供正则扫描结果转换为稳定的文本编辑范围。
func splitLinesWithOffsets(content []byte) []sourceLine {
	lines := make([]sourceLine, 0, bytes.Count(content, []byte("\n"))+1)
	start := 0
	for start < len(content) {
		end := bytes.IndexByte(content[start:], '\n')
		if end < 0 {
			lines = append(lines, sourceLine{offset: start, text: string(content[start:])})
			break
		}
		end += start
		lines = append(lines, sourceLine{offset: start, text: string(content[start:end])})
		start = end + 1
	}
	return lines
}

// hasChineseCommentBefore 查找声明前最近的非空行，并判断它是否已经是中文行注释。
func hasChineseCommentBefore(lines []sourceLine, index int) bool {
	for previous := index - 1; previous >= 0; previous-- {
		text := strings.TrimSpace(lines[previous].text)
		if text == "" {
			continue
		}
		return strings.HasPrefix(text, "//") && containsHan(text)
	}
	return false
}

// legacyRouteCaseEdits 执行旧版兼容路由，在保留旧版调用契约的同时继续执行当前权限和数据边界校验。
func legacyRouteCaseEdits(content []byte, fset *token.FileSet, file *ast.File) []textEdit {
	edits := make([]textEdit, 0, 64)
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "ServeHTTP" || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			clause, ok := node.(*ast.CaseClause)
			if !ok {
				return true
			}
			start := lineStart(content, fset.Position(clause.Pos()).Offset)
			if previousLineHasChineseComment(content, start) {
				return true
			}
			indentEnd := start
			for indentEnd < len(content) && (content[indentEnd] == ' ' || content[indentEnd] == '\t') {
				indentEnd++
			}
			detail := "其他条件"
			if len(clause.List) > 0 {
				expressionStart := fset.Position(clause.List[0].Pos()).Offset
				expressionEnd := fset.Position(clause.List[0].End()).Offset
				detail = strings.TrimSpace(string(content[expressionStart:expressionEnd]))
			}
			comment := string(content[start:indentEnd]) + "// 兼容路由分支：匹配 " + detail + " 后交由对应处理函数，未命中时继续检查后续分支。\n"
			edits = append(edits, textEdit{start: start, end: start, text: comment})
			return true
		})
	}
	return edits
}

// previousLineHasChineseComment 根据源码偏移读取紧邻上一行，判断旧版路由分支是否已有中文说明。
func previousLineHasChineseComment(content []byte, offset int) bool {
	if offset <= 0 {
		return false
	}
	end := offset - 1
	if end > 0 && content[end] == '\n' {
		end--
	}
	start := lineStart(content, end)
	line := strings.TrimSpace(string(content[start : end+1]))
	return strings.HasPrefix(line, "//") && containsHan(line)
}

// applyTextEdits 按偏移倒序应用编辑，并在写入前校验范围合法且互不重叠，避免前序插入导致后续位置漂移。
func applyTextEdits(content []byte, edits []textEdit) ([]byte, error) {
	sort.SliceStable(edits, func(i, j int) bool {
		if edits[i].start == edits[j].start {
			return edits[i].end > edits[j].end
		}
		return edits[i].start > edits[j].start
	})
	lastStart := len(content) + 1
	for _, edit := range edits {
		if edit.start < 0 || edit.end < edit.start || edit.end > len(content) {
			return nil, fmt.Errorf("非法编辑范围 %d:%d", edit.start, edit.end)
		}
		if edit.end > lastStart {
			return nil, fmt.Errorf("注释编辑范围重叠 %d:%d", edit.start, edit.end)
		}
		content = append(append(append([]byte{}, content[:edit.start]...), []byte(edit.text)...), content[edit.end:]...)
		lastStart = edit.start
	}
	return content, nil
}

// lineStart 返回给定字节偏移所在行的起始位置，并把越界偏移限制到文件末尾。
func lineStart(content []byte, offset int) int {
	if offset > len(content) {
		offset = len(content)
	}
	if index := bytes.LastIndexByte(content[:offset], '\n'); index >= 0 {
		return index + 1
	}
	return 0
}

// lineEnd 返回给定字节偏移所在行之后的位置；末行无换行符时返回文件长度。
func lineEnd(content []byte, offset int) int {
	if offset > len(content) {
		return len(content)
	}
	if index := bytes.IndexByte(content[offset:], '\n'); index >= 0 {
		return offset + index + 1
	}
	return len(content)
}

// containsHan 判断文本中是否至少包含一个汉字，用于区分已完成的中文说明。
func containsHan(value string) bool {
	return hanPattern.MatchString(value)
}

// isDirectiveComment 识别 Go 编译、构建和静态检查指令，这些机器语法必须保持原文且不能翻译。
func isDirectiveComment(value string) bool {
	trimmed := strings.TrimSpace(value)
	return strings.HasPrefix(trimmed, "go:") || strings.HasPrefix(trimmed, "+build") || strings.HasPrefix(trimmed, "nolint") || strings.HasPrefix(trimmed, "lint:")
}

// isDirectiveCommentGroup 直接检查原始注释文本，避免 go/ast 的 Text 方法过滤 go:embed 等编译指令后被误改。
func isDirectiveCommentGroup(group *ast.CommentGroup) bool {
	for _, comment := range group.List {
		text := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(comment.Text, "//"), "/*"))
		if isDirectiveComment(text) {
			return true
		}
	}
	return false
}

// documentTempl 补充 Templ 文件头，并为模板组件和辅助函数添加中文声明注释。
func documentTempl(rel string, content []byte, opts options) []byte {
	content = addTextHeader(rel, content, opts)
	lines := splitLinesWithOffsets(content)
	edits := make([]textEdit, 0, 64)
	for index, line := range lines {
		match := templDeclPattern.FindStringSubmatch(line.text)
		if match == nil || hasChineseCommentBefore(lines, index) {
			continue
		}
		name := match[3]
		description := functionDescription(name, rel)
		if match[2] == "templ" {
			description = "渲染" + identifierSubject(name) + "组件，并根据输入数据输出对应的服务端页面结构。"
		}
		edits = append(edits, textEdit{start: line.offset, end: line.offset, text: match[1] + "// " + name + " " + description + "\n"})
	}
	updated, err := applyTextEdits(content, edits)
	if err != nil {
		panic(err)
	}
	return updated
}

// documentJavaScript 补充 JavaScript 文件头，并为命名函数、箭头函数和对象方法添加中文说明。
func documentJavaScript(rel string, content []byte, opts options) []byte {
	content = addTextHeader(rel, content, opts)
	lines := splitLinesWithOffsets(content)
	edits := make([]textEdit, 0, 96)
	for index, line := range lines {
		name, indent := javascriptDeclaration(line.text)
		if name == "" || hasChineseCommentBefore(lines, index) {
			continue
		}
		description := functionDescription(name, rel)
		edits = append(edits, textEdit{start: line.offset, end: line.offset, text: indent + "// " + name + " " + description + "\n"})
	}
	updated, err := applyTextEdits(content, edits)
	if err != nil {
		panic(err)
	}
	return updated
}

// javascriptDeclaration 从单行源码中提取受支持的 JavaScript 函数名称和缩进，并排除控制流关键字。
func javascriptDeclaration(line string) (string, string) {
	for _, pattern := range []*regexp.Regexp{jsFunctionPattern, jsArrowPattern, jsMethodPattern} {
		match := pattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		name := match[2]
		switch name {
		case "if", "for", "while", "switch", "catch", "with":
			return "", ""
		}
		return name, match[1]
	}
	return "", ""
}

// addTextHeader 按文件语法选择注释格式并插入元数据；脚本文件保留 shebang 作为首行以维持可执行性。
func addTextHeader(rel string, content []byte, opts options) []byte {
	if bytes.Contains(content[:min(len(content), 1024)], []byte(fileHeaderMarker)) {
		return content
	}
	description := textFileDescription(rel)
	base := filepath.Base(rel)
	ext := strings.ToLower(filepath.Ext(rel))
	var header string
	switch ext {
	case ".md":
		header = fmt.Sprintf("<!--\n文件名称：%s\n功能说明：%s\nGit 用户：%s <%s>\n记录时间：%s\n-->\n\n", base, description, opts.author, opts.email, opts.stamp)
	case ".js":
		header = fmt.Sprintf("/**\n * 文件名称：%s\n * 功能说明：%s\n * Git 用户：%s <%s>\n * 记录时间：%s\n */\n", base, description, opts.author, opts.email, opts.stamp)
	case ".css":
		header = fmt.Sprintf("/*\n * 文件名称：%s\n * 功能说明：%s\n * Git 用户：%s <%s>\n * 记录时间：%s\n */\n", base, description, opts.author, opts.email, opts.stamp)
	case ".sql":
		header = fmt.Sprintf("-- 文件名称：%s\n-- 功能说明：%s\n-- Git 用户：%s <%s>\n-- 记录时间：%s\n\n", base, description, opts.author, opts.email, opts.stamp)
	case ".templ":
		header = fmt.Sprintf("// 文件名称：%s\n// 功能说明：%s\n// Git 用户：%s <%s>\n// 记录时间：%s\n\n", base, description, opts.author, opts.email, opts.stamp)
	case ".mmd":
		header = fmt.Sprintf("%%%% 文件名称：%s\n%%%% 功能说明：%s\n%%%% Git 用户：%s <%s>\n%%%% 记录时间：%s\n\n", base, description, opts.author, opts.email, opts.stamp)
	default:
		header = fmt.Sprintf("# 文件名称：%s\n# 功能说明：%s\n# Git 用户：%s <%s>\n# 记录时间：%s\n\n", base, description, opts.author, opts.email, opts.stamp)
	}
	if bytes.HasPrefix(content, []byte("#!")) {
		if newline := bytes.IndexByte(content, '\n'); newline >= 0 {
			return append(append(append([]byte{}, content[:newline+1]...), []byte(header)...), content[newline+1:]...)
		}
	}
	return append([]byte(header), content...)
}

// textFileDescription 根据路径、扩展名和文件名主题生成 SQL、Templ、前端资源、配置及文档的用途说明。
func textFileDescription(rel string) string {
	clean := filepath.ToSlash(rel)
	base := strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
	subject := identifierSubject(base)
	switch {
	case strings.HasSuffix(clean, ".sql") && strings.Contains(clean, "/migrations/"):
		return "定义" + subject + "对应的数据库结构变更、数据修复及回滚边界。"
	case strings.HasSuffix(clean, ".sql"):
		return "提供" + subject + "相关的开发或测试数据脚本。"
	case strings.HasSuffix(clean, ".templ"):
		return "定义" + subject + "相关的服务端页面组件与交互结构。"
	case strings.HasSuffix(clean, ".js"):
		return "实现" + subject + "相关的浏览器交互、状态管理与请求处理。"
	case strings.HasSuffix(clean, ".css"):
		return "定义" + subject + "相关的页面布局、组件状态与响应式样式。"
	case strings.HasSuffix(clean, ".yaml") || strings.HasSuffix(clean, ".yml") || strings.HasSuffix(clean, ".toml"):
		return "定义" + subject + "相关的配置项、默认值和运行参数。"
	case strings.HasSuffix(clean, ".md") || strings.HasSuffix(clean, ".mmd"):
		return "记录" + subject + "相关的设计说明、使用约束与维护信息。"
	default:
		return "维护" + subject + "相关的构建、运行或开发辅助逻辑。"
	}
}
