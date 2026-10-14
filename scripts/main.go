package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	retries    = 3
	retryDelay = 30 * time.Second
)

var (
	cnPattern    = regexp.MustCompile(`(?i)^cn$|^cn[-_]|[-_]cn$|[-_]cn[-_]|china|geolocation-cn`)
	cnDomainRE   = regexp.MustCompile(`(?i)\.(cn|hk|mo|tw)$`)
	atAnnotation = regexp.MustCompile(`:@(\S+)$`)
	labelRE      = regexp.MustCompile(`\\\.([a-zA-Z0-9][a-zA-Z0-9-]*)`)
	strictLabel  = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?$`)
	prefixRE     = regexp.MustCompile(`^(?:full:|domain:|regexp:|keyword:|ext:\S+:)`)
	regexChars   = regexp.MustCompile(`[\\^$+*?{}\[\]()|]`)
	cnSuffixRE   = regexp.MustCompile(`(?i)-!cn$`)
	excludedTags = map[string]struct{}{
		"category-ads-all":       {},
		"ru-blocked":             {},
		"ru-blocked-all":         {},
		"ru-blocked-community":   {},
		"category-ads-ir":        {},
		"category-ads":           {},
		"adblock":                {},
		"adblockplus":            {},
		"ad":                     {},
		"antifilter-download":    {},
		"direct":                 {},
		"geolocation":            {},
		"0":                      {},
		"0x0":                    {},
		"code":                   {},
		"reject":                 {},
		"proxy":                  {},
	}
	httpClient = &http.Client{Timeout: 300 * time.Second}
)

type strSet map[string]struct{}

func (s strSet) add(v string)         { s[v] = struct{}{} }
func (s strSet) has(v string) bool    { _, ok := s[v]; return ok }
func (s strSet) sorted() []string {
	out := make([]string, 0, len(s))
	for k := range s {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

type tagSet map[string]strSet

func (t tagSet) add(tag, entry string) {
	if t[tag] == nil {
		t[tag] = make(strSet)
	}
	t[tag].add(entry)
}

func (t tagSet) sortedKeys() []string {
	keys := make([]string, 0, len(t))
	for k := range t {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func isCNTag(tag string) bool {
	return cnPattern.MatchString(tag)
}

func isExcludedTag(tag string) bool {
	_, ok := excludedTags[tag]
	return ok
}

func normalizeTag(tag string) string {
	tag = cnSuffixRE.ReplaceAllString(tag, "")
	return tag
}

func isCNAnnotation(annotation string) bool {
	for _, p := range strings.Split(annotation, ",@") {
		p = strings.TrimLeft(p, "@")
		if !strings.HasPrefix(p, "!") && cnPattern.MatchString(p) {
			return true
		}
	}
	return false
}

func extractDomainFromRegex(pattern string) string {
	matches := labelRE.FindAllStringSubmatch(pattern, -1)
	var parts []string
	for i := len(matches) - 1; i >= 0; i-- {
		label := matches[i][1]
		if !strictLabel.MatchString(label) {
			break
		}
		parts = append([]string{label}, parts...)
	}
	if len(parts) >= 2 {
		return strings.Join(parts, ".")
	}
	return ""
}

func processEntry(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.HasPrefix(s, "#") {
		return ""
	}
	s = prefixRE.ReplaceAllString(s, "")
	if s == "" {
		return ""
	}
	if m := atAnnotation.FindStringSubmatch(s); m != nil {
		if isCNAnnotation(m[1]) {
			return ""
		}
		s = s[:len(s)-len(m[0])]
	}
	if s == "" {
		return ""
	}
	if regexChars.MatchString(s) {
		return extractDomainFromRegex(s)
	}
	if !strings.Contains(s, ".") && !strings.Contains(s, ":") {
		return ""
	}
	if !isIPEntry(s) && cnDomainRE.MatchString(s) {
		return ""
	}
	return s
}

func isIPEntry(s string) bool {
	if strings.Contains(s, "/") {
		_, _, err := net.ParseCIDR(s)
		return err == nil
	}
	return net.ParseIP(s) != nil
}

func fetch(url string) ([]byte, error) {
	var lastErr error
	for i := 0; i < retries; i++ {
		if i > 0 {
			fmt.Printf("  [попытка %d/%d] повтор: %s\n", i+1, retries, url)
			time.Sleep(retryDelay)
		}
		req, _ := http.NewRequest("GET", url, nil)
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
		resp, err := httpClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != 200 {
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			continue
		}
		return body, nil
	}
	return nil, fmt.Errorf("ПРОПУЩЕНО после %d попыток: %w", retries, lastErr)
}

type dlcYAML struct {
	Lists []struct {
		Name  interface{} `yaml:"name"`
		Rules []string    `yaml:"rules"`
	} `yaml:"lists"`
}

func parseDLC(data []byte, out tagSet) {
	var dlc dlcYAML
	if err := yaml.Unmarshal(data, &dlc); err != nil {
		fmt.Println("  ошибка парсинга DLC YAML:", err)
		return
	}
	skipped := 0
	for _, entry := range dlc.Lists {
		tag := strings.ToLower(fmt.Sprint(entry.Name))
		tag = normalizeTag(tag)
		if isCNTag(tag) || isExcludedTag(tag) {
			skipped++
			continue
		}
		for _, rule := range entry.Rules {
			if e := processEntry(rule); e != "" {
				out.add(tag, e)
			}
		}
	}
	fmt.Printf("  обработано тегов: %d, пропущено CN: %d\n", len(dlc.Lists), skipped)
}

func parseLines(data []byte, tag string, out tagSet) {
	tag = normalizeTag(tag)
	if isExcludedTag(tag) {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		if e := processEntry(line); e != "" {
			out.add(tag, e)
		}
	}
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "catalog" {
		runCatalogOnly()
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "speedtest" {
		runSpeedtestOnly()
		return
	}

	all := make(tagSet)

	fmt.Println("=== v2fly/domain-list-community ===")
	if data, err := fetch("https://github.com/v2fly/domain-list-community/releases/latest/download/dlc.dat_plain.yml"); err != nil {
		fmt.Println(" ", err)
	} else {
		parseDLC(data, all)
	}

	fmt.Println("=== Loyalsoldier/v2ray-rules-dat (текст) ===")
	loyalsoldierBase := "https://github.com/Loyalsoldier/v2ray-rules-dat/releases/latest/download"
	for _, pair := range [][2]string{
		{"proxy-list.txt", "proxy"},
		{"gfw.txt", "gfw"},
		{"reject-list.txt", "reject"},
		{"direct-list.txt", "direct"},
		{"greatfire.txt", "greatfire"},
		{"win-spy.txt", "win-spy"},
		{"win-update.txt", "win-update"},
		{"win-extra.txt", "win-extra"},
	} {
		fname, tag := pair[0], pair[1]
		if data, err := fetch(loyalsoldierBase + "/" + fname); err != nil {
			fmt.Println(" ", err)
		} else {
			parseLines(data, tag, all)
		}
	}

	fmt.Println("=== itdoginfo/allow-domains ===")
	itdogBase := "https://raw.githubusercontent.com/itdoginfo/allow-domains/main/Russia"
	for _, pair := range [][2]string{
		{itdogBase + "/inside-raw.lst", "itDog-russia-inside"},
		{itdogBase + "/outside-raw.lst", "itDog-russia-outside"},
	} {
		if data, err := fetch(pair[0]); err != nil {
			fmt.Println(" ", err)
		} else {
			parseLines(data, pair[1], all)
		}
	}

	fmt.Println("=== antifilter.download ===")
	for _, pair := range [][2]string{
		{"https://antifilter.download/list/allyouneed.lst", "antifilter"},
		{"https://community.antifilter.download/list/community.lst", "antifilter-community"},
		{"https://community.antifilter.download/list/domains.lst", "antifilter-community"},
	} {
		if data, err := fetch(pair[0]); err != nil {
			fmt.Println(" ", err)
		} else {
			parseLines(data, pair[1], all)
		}
	}

	fmt.Println("=== .dat файлы (protobuf) ===")
	for _, src := range []struct {
		url   string
		dtype string
	}{
		{"https://github.com/Loyalsoldier/v2ray-rules-dat/releases/latest/download/geoip.dat", "geoip"},
		{"https://github.com/v2fly/geoip/releases/latest/download/geoip.dat", "geoip"},
		{"https://github.com/runetfreedom/russia-v2ray-rules-dat/releases/latest/download/geoip.dat", "geoip"},
		{"https://github.com/runetfreedom/russia-v2ray-rules-dat/releases/latest/download/geosite.dat", "geosite"},
		{"https://github.com/DanielLavrushin/b4geoip/releases/latest/download/geoip.dat", "geoip"},
	} {
		fmt.Printf("  %s\n", src.url)
		data, err := fetch(src.url)
		if err != nil {
			fmt.Println(" ", err)
			continue
		}
		if src.dtype == "geoip" {
			parseGeoIPDat(data, all)
		} else {
			parseGeoSiteDat(data, all)
		}
	}

	fmt.Println("=== Запись source/ ===")
	active := make(strSet)
	for tag, entries := range all {
		if len(entries) > 0 && !isCNTag(tag) && !isExcludedTag(tag) {
			active.add(tag)
		}
	}
	os.RemoveAll(listRoot)
	for tag := range active {
		writeFile(listPath(tag), []byte(strings.Join(all[tag].sorted(), "\n")+"\n"))
	}
	fmt.Printf("  записано %d тегов\n", len(active))

	repo := envOr("GEO_REPO", "owner/repo")
	raw := host{dir: "db", base: "https://raw.githubusercontent.com/" + repo + "/" + envOr("GEO_BRANCH", "main") + "/"}
	pages := host{dir: "site/db", base: strings.TrimSuffix(envOr("GEO_PAGES_URL", "https://owner.github.io/repo"), "/") + "/"}
	now := time.Now().UTC()

	fmt.Println("=== Генерация каталога ===")
	catalog, catalogErr := buildCatalog(active, now)
	if catalogErr != nil {
		fmt.Println(" ", catalogErr)
	}

	fmt.Println("=== Генерация db/ и site/db/ ===")
	for _, h := range [...]host{raw, pages} {
		h.writeIndex(active)
		if catalogErr == nil {
			h.writeCatalog(catalog)
		}
	}
	fmt.Printf("  %d записей\n", len(active))

	fmt.Println("=== Генерация db/speedtest.json ===")
	buildSpeedtest(now)

	fmt.Println("=== Генерация README.md ===")
	writeREADME(raw.base, pages.base, "https://github.com/"+repo+"/releases/latest/download/", len(active), len(catalog.Categories), len(catalog.Services), now)

	fmt.Println("=== Генерация geodat/ ===")
	os.MkdirAll("geodat", 0755)
	geoSiteData := buildGeoSiteDat(all)
	geoIPData := buildGeoIPDat(all)
	os.WriteFile("geodat/geosite_GA.dat", geoSiteData, 0644)
	os.WriteFile("geodat/geoip_GA.dat", geoIPData, 0644)
	fmt.Printf("  geosite_GA.dat: %d байт, geoip_GA.dat: %d байт\n", len(geoSiteData), len(geoIPData))

	fmt.Println("=== Готово ===")
}

func writeREADME(rawBase, pagesBase, releaseBase string, count, catalogCategories, catalogServices int, now time.Time) {
	block := func(urls ...string) []string {
		return append(append([]string{"```"}, urls...), "```", "")
	}
	mirrored := func(paths ...string) []string {
		urls := make([]string, 0, 2*len(paths))
		for _, base := range [...]string{pagesBase, rawBase} {
			for _, path := range paths {
				urls = append(urls, base+path)
			}
		}
		return block(urls...)
	}

	lines := []string{
		"# Geo-Aggregator",
		"",
		"Автономный агрегатор GeoIP и GeoSite данных. Объединяет мировые и российские базы в единые текстовые списки по категориям, обновляется ежедневно.",
		"",
		"## Использование",
		"",
		"Списки и индексы опубликованы по двум адресам с одинаковыми путями: GitHub Pages и raw.githubusercontent.com. Ссылки внутри индекса ведут на тот же адрес, с которого он получен.",
		"",
		"Прямая ссылка на категорию (<буква> — первый символ тега в нижнем регистре):",
	}
	lines = append(lines, mirrored(listRoot+"/<буква>/<tag>.txt", listPath("youtube"))...)
	lines = append(lines, "Индекс всех категорий:")
	lines = append(lines, mirrored("db/database.json", "db/database.json.gz")...)
	lines = append(lines, "Geo-файлы для v2ray/v2fly (последний релиз и raw):")
	lines = append(lines, block(
		releaseBase+"geosite_GA.dat",
		releaseBase+"geoip_GA.dat",
		rawBase+"geodat/geosite_GA.dat",
		rawBase+"geodat/geoip_GA.dat",
	)...)

	if catalogServices > 0 {
		lines = append(lines, "Каталог сервисов — категории и входящие в них теги:")
		lines = append(lines, mirrored("db/catalog.json", "db/catalog.json.gz")...)
		lines = append(lines,
			fmt.Sprintf("%d категорий, %d сервисов. Состав задаёт `db/catalog.map.yml`; ссылка на список тега собирается из полей `base` и `src`.",
				catalogCategories, catalogServices),
			"",
			"> Каталог составляется вручную: категории, названия и иконки не выводятся из данных автоматически. Заметили неточность, неверную категорию или отсутствующий сервис — откройте issue или pull request.",
		)
	}

	lines = append(lines,
		"",
		"## Источники",
		"",
		"| Репозиторий | Данные |",
		"|---|---|",
		"| [Loyalsoldier/v2ray-rules-dat](https://github.com/Loyalsoldier/v2ray-rules-dat) | IP + домены (proxy, gfw, reject и др.) |",
		"| [v2fly/geoip](https://github.com/v2fly/geoip) | IP-диапазоны по странам и сервисам |",
		"| [v2fly/domain-list-community](https://github.com/v2fly/domain-list-community) | Домены (1400+ тегов) |",
		"| [runetfreedom/russia-v2ray-rules-dat](https://github.com/runetfreedom/russia-v2ray-rules-dat) | IP + домены РФ (заблокированные) |",
		"| [itdoginfo/allow-domains](https://github.com/itdoginfo/allow-domains) | Домены РФ (inside/outside) |",
		"| [antifilter.download](https://antifilter.download) | IP-адреса + домены (АнтиФильтр) |",
		"| [DanielLavrushin/b4geoip](https://github.com/DanielLavrushin/b4geoip) | IP-диапазоны (расширенная база RUNETFREEDOM) |",
		"",
		"---",
		"",
		fmt.Sprintf("*Автоматически сгенерировано GitHub Actions · %d категорий · %s*", count, now.Format("2006-01-02 15:04 UTC")),
		"",
	)
	os.WriteFile("README.md", []byte(strings.Join(lines, "\n")), 0644)
}
