package biz

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"os"
	"sync"

	"github.com/GoAdminGroup/go-admin/modules/config"
)

// Translator 多语言翻译引擎
type Translator struct {
	locale   string
	messages map[string]string
	aliases  map[string]string // key → canonical key，值相同但已从 JSON 中清理的 key
	mu       sync.RWMutex
}

var (
	globalTranslator    *Translator
	goAdminConfig       *config.Config // go-admin 全局配置指针，供运行期改语种
	systemDefaultLocale = "zh-CN"      // 系统默认语种（site 设置），cookie=auto 时回退
	defaultLocaleMu     sync.RWMutex   // 保护 systemDefaultLocale（site 编辑会运行期改写）

	// 品牌文案（左侧菜单 logo / 浏览器标题 / 登录页标题）中文原文，切回中文时恢复。
	brandOriginals map[string]string
	brandMu        sync.RWMutex
)

// InitI18n 初始化翻译引擎, locale: "zh-CN" / "en-US"
func InitI18n(locale string) {
	globalTranslator = &Translator{
		locale:   locale,
		messages: make(map[string]string),
		aliases:  make(map[string]string),
	}

	globalTranslator.loadLocale(locale)
}

// loadLocale 从 JSON 文件加载语言包, 深度展开嵌套 key
func (t *Translator) loadLocale(locale string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	// 清空已有翻译
	t.messages = make(map[string]string)
	t.aliases = make(map[string]string)
	var filePath string
	i18nBasePath := fmt.Sprintf("%s/i18n/i18n_system", BASEPATH)
	switch locale {
	case "en-US", "en":
		filePath = fmt.Sprintf("%s/en-US.json", i18nBasePath)
	default:
		filePath = fmt.Sprintf("%s/zh-CN.json", i18nBasePath)

	}

	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		Logger.Error("err: %s", err)
		return
	}
	data, err := ioutil.ReadFile(filePath)
	if err != nil {
		return
	}

	rawMessages := make(map[string]interface{})
	if err := json.Unmarshal(data, &rawMessages); err != nil {
		return
	}

	// 展开 JSON → 平面 map
	flattenJSON(rawMessages, "", t.messages)

	// 自动构建别名表：遍历已加载的 common.* key，记录其值
	// 允许 biz.T("模块.key") 在 JSON 中已删除该 key 时，仍能找到对应的 common.* 值
	commonValueMap := make(map[string]string) // value → canonical common key
	for k, v := range t.messages {
		if len(k) >= 7 && k[:7] == "common." {
			// 如果同一个值有多个 common.* key，取最短 key 作为 canonical
			if existing, ok := commonValueMap[v]; !ok || len(k) < len(existing) {
				commonValueMap[v] = k
			}
		}
	}
	// 对非 common key，如果值匹配 common.*，则记录别名
	for k, v := range t.messages {
		if len(k) >= 7 && k[:7] == "common." {
			continue
		}
		if canonical, ok := commonValueMap[v]; ok {
			t.aliases[k] = canonical
		}
	}
	t.locale = locale
}

// flattenJSON 将嵌套 JSON 展开为 "a.b.c": "value" 平面 map
func flattenJSON(data map[string]interface{}, prefix string, result map[string]string) {
	for key, value := range data {
		fullKey := key
		if prefix != "" {
			fullKey = prefix + "." + key
		}
		switch v := value.(type) {
		case string:
			result[fullKey] = v
		case map[string]interface{}:
			flattenJSON(v, fullKey, result)
		default:
			result[fullKey] = fmt.Sprintf("%v", v)
		}
	}
}

// SyncLocale 同步项目翻译器与 go-admin 的当前语言设置
// 当用户在管理后台切换语种时自动更新项目内部的 globalTranslator
func SyncLocale() {
	if globalTranslator == nil {
		return
	}
	gaLang := config.GetLanguage()
	if gaLang == "" {
		return
	}

	// 统一语言 key 格式
	normalizedLang, _ := normalizeLocale(gaLang)
	// 快速检查：语言未变化则跳过（不影响并发安全）
	globalTranslator.mu.RLock()
	same := globalTranslator.locale == normalizedLang
	globalTranslator.mu.RUnlock()
	if same {
		return
	}
	// 语言已变化，重新加载翻译文件
	globalTranslator.loadLocale(normalizedLang)
	// 同时刷新菜单翻译，确保新增菜单也被注册到 language.Lang
	RefreshMenuI18n()
	// 同步品牌文案（左侧菜单 logo / 浏览器标题 / 登录页标题）
	applyBrandLocale(normalizedLang)
}

// T 翻译 key, 支持 %s %d 等格式化占位符
// 查找顺序：messages → aliases → 返回 key 原字符串
func T(key string, args ...interface{}) string {
	if globalTranslator == nil {
		return key
	}
	globalTranslator.mu.RLock()
	msg, ok := globalTranslator.messages[key]
	if !ok {
		// 尝试通过别名查找（该 key 已从 JSON 中清理，值同 common.*）
		if canonical, hasAlias := globalTranslator.aliases[key]; hasAlias {
			msg, ok = globalTranslator.messages[canonical]
		}
	}
	globalTranslator.mu.RUnlock()
	if !ok {
		return key
	}
	if len(args) > 0 {
		return fmt.Sprintf(msg, args...)
	}
	return msg
}

// TForLang 按指定语种翻译系统文案（用于导出等需按语种取词的场景，不改动全局 translator）。
// 先查目标语种，未命中回退 zh-CN，再回退 key 本身。
func TForLang(key, lang string) string {
	lang = normalizeLang(lang)
	if msg := lookupSystemMessage(key, lang); msg != "" {
		return msg
	}
	if lang != "zh-CN" {
		if msg := lookupSystemMessage(key, "zh-CN"); msg != "" {
			return msg
		}
	}
	return key
}

// lookupSystemMessage 读取指定语种系统语言包并扁平化查找 key（纯函数，无全局状态）。
func lookupSystemMessage(key, lang string) string {
	file := "zh-CN.json"
	if lang == "en" || lang == "en-US" {
		file = "en-US.json"
	}
	filePath := fmt.Sprintf("%s/i18n/i18n_system/%s", BASEPATH, file)
	data, err := ioutil.ReadFile(filePath)
	if err != nil {
		return ""
	}
	raw := make(map[string]interface{})
	if err := json.Unmarshal(data, &raw); err != nil {
		return ""
	}
	msgs := make(map[string]string)
	flattenJSON(raw, "", msgs)
	return msgs[key]
}

// E 创建翻译后的错误
func E(key string, args ...interface{}) error {
	return fmt.Errorf(T(key, args...))
}

// GetLocale 获取当前语言
func GetLocale() string {
	if globalTranslator == nil {
		return "zh-CN"
	}
	globalTranslator.mu.RLock()
	defer globalTranslator.mu.RUnlock()
	return globalTranslator.locale
}

// SetLocale 切换语言，如果语种未变化则跳过加载
// locale 支持 GoAdmin 的语种值: "en" (→"en-US"), "zh-CN" (→"zh-CN")
func SetLocale(locale string) {
	if globalTranslator == nil {
		return
	}
	if locale == "" {
		return
	}
	normalized, _ := normalizeLocale(locale)
	globalTranslator.mu.RLock()
	same := globalTranslator.locale == normalized
	globalTranslator.mu.RUnlock()
	if same {
		return
	}
	globalTranslator.loadLocale(normalized)
}

// normalizeLocale 归一化语种标识，返回（项目翻译包语种, go-admin 全局语种）。
// 支持 "en"/"en-US"→en-US/en；"cn"/"zh"/"zh-CN"/"zh-cn"→zh-CN/cn；其余回退中文。
func normalizeLocale(lang string) (full string, ga string) {
	switch lang {
	case "en", "en-US", "en-us":
		return "en-US", "en"
	default:
		return "zh-CN", "cn"
	}
}

// SetGoAdminConfig 注入 go-admin 全局配置指针，供 ApplyLocale 运行期改语种。
// 同时缓存品牌文案（title/logo/mini_logo/login_title/login_logo）中文原文，供切回中文时恢复。
func SetGoAdminConfig(cfg *config.Config) {
	goAdminConfig = cfg
	brandMu.Lock()
	brandOriginals = map[string]string{
		"title":       cfg.Title,
		"logo":        string(cfg.Logo),
		"mini_logo":   string(cfg.MiniLogo),
		"login_title": cfg.LoginTitle,
		"login_logo":  string(cfg.LoginLogo),
	}
	brandMu.Unlock()
}

// CacheSystemDefaultLocale 缓存系统默认语种（site 设置，cookie=auto 时回退目标）。
func CacheSystemDefaultLocale() {
	SetSystemDefaultLocale(config.GetLanguage())
}

// SetSystemDefaultLocale 运行期刷新系统默认语种。
// 供 site 语言设置变更（/admin/info/site/edit）时调用，避免中间件用旧缓存覆盖新默认。
func SetSystemDefaultLocale(lang string) {
	if lang == "" {
		return
	}
	full, _ := normalizeLocale(lang)
	defaultLocaleMu.Lock()
	systemDefaultLocale = full
	defaultLocaleMu.Unlock()
}

// SystemDefaultLocale 返回缓存的系统默认语种。
func SystemDefaultLocale() string {
	defaultLocaleMu.RLock()
	defer defaultLocaleMu.RUnlock()
	if systemDefaultLocale == "" {
		return "zh-CN"
	}
	return systemDefaultLocale
}

// ApplyLocale 切当前请求/会话的有效语种：项目翻译器 + go-admin 全局语言（驱动 language.Get 与菜单）。
func ApplyLocale(locale string) {
	full, ga := normalizeLocale(locale)
	if globalTranslator != nil {
		globalTranslator.mu.RLock()
		same := globalTranslator.locale == full && config.GetLanguage() == ga
		globalTranslator.mu.RUnlock()
		if same {
			return
		}
		globalTranslator.loadLocale(full)
	}
	if goAdminConfig != nil {
		_ = goAdminConfig.Update(map[string]string{"language": ga})
	}
	applyBrandLocale(full)
}

// applyBrandLocale 按语种切换 go-admin 品牌文案（左侧菜单 logo、浏览器标题、登录页标题）。
// 品牌名复用已有 key login.title，迷你 logo 复用新增 key login.mini_logo（英文 "DT"）。
// 切回中文时统一恢复 config.json 原文。
func applyBrandLocale(full string) {
	if goAdminConfig == nil {
		return
	}
	brandMu.RLock()
	originals := brandOriginals
	brandMu.RUnlock()

	updates := make(map[string]string)
	if full == "en-US" {
		en := T("login.title")
		if en == "" || en == "login.title" {
			return // 无译文，保持原文
		}
		updates["title"] = en
		updates["logo"] = en
		updates["login_title"] = en
		updates["login_logo"] = en
		if mini := T("login.mini_logo"); mini != "" && mini != "login.mini_logo" {
			updates["mini_logo"] = mini
		}
	} else {
		// 切回中文：恢复 config.json 原文
		for _, k := range []string{"title", "logo", "mini_logo", "login_title", "login_logo"} {
			if v, ok := originals[k]; ok {
				updates[k] = v
			}
		}
	}
	if len(updates) > 0 {
		_ = goAdminConfig.Update(updates)
	}
}
