package runes

import (
	"strings"
	"testing"
)

// The texts are the ones the app met, or short posts in the languages
// crypto is written in most. What cannot be told is not said to be in
// another language.
func TestNotEnglish(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		text string
		want bool
	}{
		"Japanese page":     {"SBIグループおよびStart 国内初の信託型円建てステーブルコイン JPYSC の取扱いを開始します", true},
		"Chinese post":      {"PQ Tracker now reads in Chinese. PQ Tracker 中文版上线了。 38 条区块链的抗量子升级进展，附来源", true},
		"Korean":            {"이더리움 재단이 새로운 업그레이드 일정을 발표했습니다", true},
		"Russian":           {"Разработчики Ethereum назвали дату следующего обновления", true},
		"Arabic":            {"أعلن مطورو إيثريوم موعد الترقية القادمة للشبكة", true},
		"German":            {"Sehen Sie sich die Krypto-Marktstatistiken an, einschließlich der Marktkapitalisierung und des Volumens", true},
		"French":            {"Le protocole lance une nouvelle version pour les utilisateurs", true},
		"Spanish":           {"El protocolo lanzó hoy su nueva versión con más liquidez para los usuarios", true},
		"Portuguese":        {"A nova versão do protocolo não é só para quem já usa, mas também para os novos", true},
		"Italian":           {"Il protocollo lancia la nuova versione per gli utenti della rete", true},
		"Dutch":             {"Het protocol is nu ook beschikbaar voor gebruikers van de nieuwe versie", true},
		"Turkish":           {"Bugün yeni bir sürüm yayımladık, çok daha hızlı ve güvenli", true},
		"Indonesian":        {"Protokol ini meluncurkan versi baru untuk pengguna yang ingin menyimpan aset dengan aman", true},
		"Vietnamese":        {"Giao thức đã ra mắt phiên bản mới cho người dùng và các nhà phát triển trong mạng", true},
		"Polish":            {"Protokół nie jest już dostępny dla nowych użytkowników, a do końca roku to się zmieni", true},
		"Czech":             {"Nová verze protokolu je k dispozici pro všechny a jako první se do ní zapojí burzy, které jsou v síti", true},
		"Hungarian":         {"Az új verzió nem csak a régi felhasználóknak készült, és már egy hete elérhető a hálózaton", true},
		"runs into a link":  {"以太坊基金会宣布了新的路线图，详情请看：https://x.com/abc/status/1", true},
		"runs on from one":  {"https://x.com/abc/status/1以太坊基金会宣布了新的路线图", true},
		"runs on a handle":  {"@VitalikButerin宣布以太坊基金会的新路线图", true},
		"runs on a hashtag": {"#ETH以太坊基金会宣布了新的路线图", true},
		"I do":              {"What do I do? I sold my ETH to buy the top", false},
		"a mint":            {"Mint a Zorb. A free mint. Mint now, a new drop is here", false},
		"a pro account":     {"Do you need a pro account? A pro user can do more. Do try a pro plan", false},
		"a few in passing":  {"Pectra blob targets, validator consolidations, gas limits, client releases, audit reports, el al la mode, testnet forks, fee markets, staking yields, bridge volumes, wallet standards, rollup upgrades, token listings, price feeds, oracle updates, grant rounds, security councils", false},
		"English":           {"The fork moves the gas limit for every client team", false},
		"English names":     {"Banco de la Nación and Banco do Brasil are to settle with the token, said El Salvador's Las Américas", false},
		"a word in Chinese": {"The team behind 以太坊 says the fork is on time for all clients in January", false},
		"math letters":      {"𝗕𝗶𝗴 𝗻𝗲𝘄𝘀 𝗳𝗼𝗿 𝘀𝘁𝗮𝗸𝗲𝗿𝘀 𝘁𝗼𝗱𝗮𝘆", false},
		"a handle":          {"@el @la @los @para gm", false},
		"tickers":           {"$DE $LA $UN $EL up 4 %", false},
		"a link":            {"https://example.org/über/für/der-die-das gm", false},
		"release notes":     {"v1.31.0 geth 0xdeadbeef00de00la, PR #4311, a7f3de la9 un0", false},
		"one word often":    {"Die Die Die Die Die Die", false},
		"too short":         {"gm 早安", false},
		"nothing":           {"", false},
	} {
		if got := NotEnglish(c.text); got != c.want {
			t.Errorf("%s: NotEnglish = %v, want %v", name, got, c.want)
		}
	}
}

// Whatever a page or post holds, it is read, and links around it change
// nothing.
func FuzzNotEnglish(f *testing.F) {
	f.Add("国内初の信託型円建てステーブルコイン")
	f.Add("Sehen Sie sich die Statistiken an, l’été d'un \xff-")
	f.Fuzz(func(t *testing.T, text string) {
		if got := NotEnglish(text); got != NotEnglish("https://example.org/der/die/das "+text+" @le $la #les") {
			t.Fatalf("%q reads otherwise beside a link", text)
		}
		if strings.TrimSpace(text) == "" && NotEnglish(text) {
			t.Fatal("nothing is in another language")
		}
	})
}
