package main

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/mmcdole/gofeed"
	"github.com/xuri/excelize/v2"
)

func main() {
	// ===== INPUT KEYWORD DINAMIS =====
	fmt.Print("Masukkan keyword validasi (pisah koma): ")
	var raw string
	fmt.Scanln(&raw)

	keywords := parseKeywords(raw)
	if len(keywords) == 0 {
		log.Fatal("Keyword tidak boleh kosong")
	}

	// ===== SETUP EXCEL =====
	f := excelize.NewFile()
	sheet := "Motor Valid"
	index, _ := f.NewSheet(sheet)
	f.SetActiveSheet(index)
	f.DeleteSheet("Sheet1")

	headers := []interface{}{
		"Judul",
		"Tanggal",
		"Sumber Media",
		"Jumlah",
		"Lokasi",
		"Plat Nomor",
		"Link",
	}
	f.SetSheetRow(sheet, "A1", &headers)

	row := 2
	batasWaktu := time.Now().AddDate(-1, 0, 0)

	// ===== BUILD QUERY =====
	query := buildQuery(keywords)
	safeQuery := url.QueryEscape(query)
	rssURL := fmt.Sprintf(
		"https://news.google.com/rss/search?q=%s&hl=id-ID&gl=ID&ceid=ID:id",
		safeQuery,
	)

	fmt.Println("Query Aktif:", query)

	// ===== FETCH RSS =====
	fp := gofeed.NewParser()
	feed, err := fp.ParseURL(rssURL)
	if err != nil {
		log.Fatal(err)
	}

	sumberFeed := feed.Title
	if sumberFeed == "" {
		sumberFeed = "Google News"
	}

	counter := 0

	for _, item := range feed.Items {
		if item.PublishedParsed != nil && item.PublishedParsed.Before(batasWaktu) {
			continue
		}

		body, err := scrapeIsiBerita(item.Link)
		if err != nil {
			continue
		}

		combined := strings.ToLower(item.Title + " " + body)

		// VALIDASI KEYWORD
		if !matchKeywords(combined, keywords) {
			continue
		}

		lokasi := cariLokasi(combined)
		jumlah := cariJumlah(combined)
		platList := cariPlatNomor(combined)

		plat := "-"
		if len(platList) > 0 {
			plat = strings.Join(platList, ", ")
		}

		rowData := []interface{}{
			item.Title,
			item.Published,
			sumberFeed,
			jumlah,
			lokasi,
			plat,
			item.Link,
		}

		f.SetSheetRow(sheet, fmt.Sprintf("A%d", row), &rowData)
		row++
		counter++

		time.Sleep(1 * time.Second)
	}

	fileName := fmt.Sprintf("motor_valid_%s.xlsx", time.Now().Format("20060102_1504"))
	if err := f.SaveAs(fileName); err != nil {
		log.Fatal(err)
	}

	fmt.Println("SELESAI")
	fmt.Println("Total valid:", counter)
	fmt.Println("File:", fileName)
}

// ================= UTIL =================

func parseKeywords(input string) []string {
	parts := strings.Split(input, ",")
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(strings.ToLower(p))
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func buildQuery(keywords []string) string {
	var quoted []string
	for _, k := range keywords {
		quoted = append(quoted, fmt.Sprintf(`"%s"`, k))
	}
	return fmt.Sprintf(
		`(motor OR sepeda motor) (%s) (polisi OR polres OR polsek) -"kecelakaan" -"tewas"`,
		strings.Join(quoted, " OR "),
	)
}

func matchKeywords(text string, keywords []string) bool {
	for _, k := range keywords {
		if strings.Contains(text, k) {
			return true
		}
	}
	return false
}

// ================= SCRAPER =================

func scrapeIsiBerita(link string) (string, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	req, _ := http.NewRequest("GET", link, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return "", err
	}

	var sb strings.Builder
	doc.Find("p").Each(func(i int, s *goquery.Selection) {
		sb.WriteString(s.Text() + " ")
	})

	return sb.String(), nil
}

// ================= REGEX =================

func cariLokasi(text string) string {
	re := regexp.MustCompile(`(?i)(polsek|polres|polda)\s+[a-z\s]+`)
	if m := re.FindString(text); m != "" {
		return strings.ToUpper(strings.TrimSpace(m))
	}
	return "TIDAK DIKETAHUI"
}

func cariJumlah(text string) string {
	re := regexp.MustCompile(`(?i)(\d+|belasan|puluhan|ratusan)\s+(motor|unit)`)
	if m := re.FindString(text); m != "" {
		return strings.ToUpper(m)
	}
	return "?"
}

func cariPlatNomor(text string) []string {
	re := regexp.MustCompile(`\b[A-Z]{1,2}\s?\d{1,4}\s?[A-Z]{0,4}\b`)
	raw := re.FindAllString(strings.ToUpper(text), -1)

	seen := map[string]bool{}
	var out []string
	for _, r := range raw {
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	return out
}
