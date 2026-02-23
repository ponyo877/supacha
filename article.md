---
title: "YouTubeのライブ配信のアーカイブ動画からスパチャ額を計算する"
emoji: "💰"
type: "tech"
topics: ["go", "youtube", "cli"]
published: false
---

## はじめに

みなさん、YouTubeのライブ配信でスパチャ（スーパーチャット）がどれくらい飛んでいるか気になったことはありませんか？
PLAYBOARDやライブランク!のようなランキングサイトはありますが「この一回の配信のスパチャ総額をサクッと知りたい」というときに使える手軽なツールが意外とありません。

そこで、YouTubeのライブ配信アーカイブのURLを渡すだけでスパチャの総額と金額ランキングを表示するCLIツール **supacha** をGoで作りました。

https://github.com/ponyo877/supacha

```
$ supacha "https://www.youtube.com/watch?v=XXXXXXXXXXX"

=== Super Chat Ranking TOP20 ===
    #         JPY    Original  User                  Time
  ───  ──────────  ──────────  ──────────────────  ──────
    1     ¥15,800     ¥15,800  @hayabusablack        5:20
    2     ¥15,800     ¥15,800  @fukui0731           43:42
    3      ¥8,000      ¥8,000  @atm6184              0:00
   ...

=== Summary by Currency ===
  JPY: ¥85,783 (40)
  USD: $10.00 (2)
--------------------------------
  Total: 42 super chats (USD: $581.89, JPY: ¥87,283)
```

:::message alert
**YouTube利用規約に関する注意**
本ツールはYouTubeの内部エンドポイントを利用してチャットリプレイデータを取得しています。
[YouTube API Developer Policies](https://developers.google.com/youtube/terms/developer-policies)では「YouTube Applicationsのスクレイピング」が明示的に禁止されており、公式APIを介さないデータ取得は **規約上グレー〜黒** です。
同様の手法を使った既存サービス（PLAYBOARD等）やライブラリ（pytchat等）が運用されている実態はありますが、YouTube側が仕様変更やアクセス制限を行えばいつでも動かなくなるリスクがあります。
本記事は技術的な仕組みの解説を目的としており、利用は自己責任でお願いします。
:::

## アプローチ

### なぜ公式APIではダメなのか

YouTube Live Streaming APIには [`superChatEvents.list`](https://developers.google.com/youtube/v3/live/docs/superChatEvents/list) というエンドポイントがあります。
しかしこのAPIには2つの大きな制約があります。

1. **チャンネルオーナー自身のOAuth認証が必要** — 第三者が他人のチャンネルのスパチャデータを取得できない
2. **過去30日間のデータのみ** — 古いアーカイブには使えない

「任意のURLを貼って集計」という用途には全く向いていません。

### チャットリプレイを使う

ライブ配信のアーカイブ動画をブラウザで開くと、チャットリプレイが右側に表示されます。
このチャットリプレイのデータはYouTubeの内部API `get_live_chat_replay` から取得されており、スパチャの金額情報も含まれています。

Pythonでは [pytchat](https://github.com/taizan-hokuto/pytchat) というライブラリがこの手法を実装していますが、Go製の同等ツールは見当たらなかったため自作しました。

## 仕組み

全体の処理フローは以下の5ステップです。

### 1. 動画ページからメタデータを抽出

まず動画ページのHTMLをGETして、以下の情報を抽出します。

```go:youtube.go
var (
	apiKeyRegex        = regexp.MustCompile(`"INNERTUBE_API_KEY"\s*:\s*"([^"]+)"`)
	clientVersionRegex = regexp.MustCompile(`"clientVersion"\s*:\s*"([^"]+)"`)
	continuationRegex  = regexp.MustCompile(`"continuation"\s*:\s*"([^"]+)"`)
	datePublishedRegex = regexp.MustCompile(`itemprop="datePublished"\s+content="([^"]+)"`)
)
```

| 情報 | 説明 |
|------|------|
| `INNERTUBE_API_KEY` | YouTube内部APIの共通キー。全ページに埋め込まれている公開値 |
| `clientVersion` | InnerTubeクライアントのバージョン文字列 |
| `continuation` | チャットリプレイの最初のページを取得するためのトークン |
| `datePublished` | 動画の公開日。為替レート取得の基準日に使う |

`apiKey` と `clientVersion` はまず `ytcfg.set({...})` ブロックを切り出し、その中から正規表現で抽出します。見つからない場合はHTML全体にフォールバックします。

```go:youtube.go
func extractAPIKeyFromYtcfg(html string) string {
	if block := extractYtcfgBlock(html); block != "" {
		if key := extractFirst(apiKeyRegex, block); key != "" {
			return key
		}
	}
	return extractFirst(apiKeyRegex, html)
}
```

continuation tokenの抽出はYouTubeのHTML構造変更に対する堅牢性を重視し、3段階のフォールバック戦略を実装しています。

1. **構造体パース** — `ytInitialData` のJSONを既知の構造体にUnmarshalし、`liveChatRenderer.continuations[].reloadContinuationData.continuation` を直接取得する。最も高速で確実な方法
2. **再帰的キー検索** — JSONを `interface{}` にUnmarshalし、再帰的に `liveChatRenderer` キーを探索する。YouTubeがJSON構造を変更しても対応できる
3. **文字列検索フォールバック** — `"liveChatRenderer"` → `"reloadContinuationData"` → `"continuation"` の順に文字列検索する最終手段

```go:youtube.go
func extractContinuation(html string) (string, error) {
	jsonStr, err := extractYtInitialData(html)
	if err != nil {
		return extractContinuationByStringSearch(html)
	}

	// 1. 構造体パース
	if token := extractContinuationByStruct(jsonStr); token != "" {
		return token, nil
	}

	// 2. 再帰的 liveChatRenderer 検索
	if token := extractContinuationByRecursive(jsonStr); token != "" {
		return token, nil
	}

	// 3. 文字列検索フォールバック
	return extractContinuationByStringSearch(jsonStr)
}
```

HTMLからの `ytInitialData` JSON切り出しでは、ブレース `{}` のバランスカウントでJSONブロックの終端を検出しています。JSON文字列内のブレースは文字列状態を追跡してカウントから除外しています。

ここが見つからない場合、その動画はライブ配信のアーカイブではないか、チャットリプレイが無効になっています。

### 2. 為替レートを取得

動画の公開日を基準に、[Frankfurter API](https://api.frankfurter.dev) からその日の為替レートを取得します。

```go:currency.go
func fetchJPYRates(ctx context.Context, client *http.Client, date string) (*ExchangeRates, error) {
	url := fmt.Sprintf("https://api.frankfurter.dev/v1/%s?base=JPY", date)
	// ...
	rates := make(map[string]float64, len(result.Rates)+1)
	rates["JPY"] = 1
	for code, rate := range result.Rates {
		if rate > 0 {
			rates[code] = 1 / rate // 1JPY=N通貨 → 1通貨=N JPY に変換
		}
	}
	return NewExchangeRates(rates), nil
}
```

APIのレスポンスは `base=JPY` で取得するため「1JPYあたりN通貨」の形式で返ってきます。これを逆数にして「1通貨 = N JPY」に変換することで、スパチャの金額に直接掛け算するだけで円換算できるようにしています。

為替レートの取得に失敗した場合は `JPY=1` のみを持つデフォルトレートにフォールバックし、JPY以外の通貨の円換算ができない旨を警告表示します。

### 3. チャットリプレイをページング取得

抽出した情報を使って `get_live_chat_replay` エンドポイントにPOSTリクエストを送ります。
APIキーはURLクエリパラメータに含めますが、`fmt.Sprintf` ではなく `net/url` で安全にエスケープしています。リクエストボディも `map[string]any` ではなく型付き構造体を使っています。

```go:replay.go
func fetchReplayPage(ctx context.Context, client *http.Client, apiKey, clientVersion, continuation string, limiter *adaptiveRateLimiter) (*replayResponse, string, error) {
	apiURL, err := buildReplayURL(apiKey)
	// ...
	body := replayRequest{
		Context: replayContext{
			Client: replayClient{
				ClientName:    "WEB",
				ClientVersion: clientVersion,
			},
		},
		Continuation: continuation,
	}
	// POST request with retry (max 4 attempts) and adaptive rate limiting
}
```

YouTubeの内部APIは大量リクエストに対して429 (Too Many Requests) を返すことがあるため、指数バックオフによるadaptive rate limitingを実装しています。429を受け取るとディレイを倍増（最大8秒）、成功すると半減させることで、APIに負荷をかけすぎない範囲で効率的に取得します。

レスポンスには次のページを取得するためのcontinuation tokenが含まれており、tokenがなくなるまでループすることで全チャットデータを取得します。

### 4. スパチャデータを抽出

レスポンスJSONの構造は深くネストされています。スパチャは `liveChatPaidMessageRenderer`（メッセージ付き）と `liveChatPaidStickerRenderer`（スタンプ）の2種類があります。

```
continuationContents
  └─ liveChatContinuation
       └─ actions[]
            └─ replayChatItemAction
                 ├─ videoOffsetTimeMsec  ← 動画開始からの経過時間
                 └─ actions[]
                      └─ addChatItemAction
                           └─ item
                                ├─ liveChatPaidMessageRenderer   ← スーパーチャット
                                └─ liveChatPaidStickerRenderer   ← スーパーステッカー
```

金額は `purchaseAmountText.simpleText` に `"¥1,234"` や `"$50.00"` のような文字列で入っています。

2種類のrendererは同じフィールド構造を持つため、`paidRenderer()` メソッドで統一的に取得しています。また、パースに失敗したメッセージ数をskippedとして返すことで、部分的なデータ欠損を検知できるようにしています。

```go:replay.go
func extractSuperChats(resp *replayResponse) (chats []superChat, skipped int) {
	lc := resp.liveChatContinuation()
	if lc == nil {
		return nil, 0
	}

	chats = make([]superChat, 0, 8)
	for _, action := range lc.Actions {
		if action.ReplayChatItemAction == nil {
			continue
		}
		offsetMsec, err := strconv.ParseInt(action.ReplayChatItemAction.VideoOffsetTimeMsec, 10, 64)
		if err != nil {
			offsetMsec = 0
		}
		for _, inner := range action.ReplayChatItemAction.Actions {
			if inner.AddChatItemAction == nil {
				continue
			}
			renderer := inner.AddChatItemAction.Item.paidRenderer() // Message と Sticker を統一取得
			if renderer == nil {
				continue
			}
			currency, amount, err := parseAmount(renderer.PurchaseAmountText.SimpleText)
			if err != nil {
				skipped++
				continue
			}
			chats = append(chats, superChat{
				Currency:   currency,
				Amount:     amount,
				AuthorName: renderer.AuthorName.SimpleText,
				OffsetMsec: offsetMsec,
			})
		}
	}
	return chats, skipped
}
```

### 5. 通貨シンボルをパースして集計

`"¥1,234"` や `"$50.00"` のような文字列から通貨と金額を分離するために正規表現を使います。
スパチャの金額表示はほとんどが `$50.00` のようなprefix形式ですが、一部の通貨では `100€` や `50.00 CHF` のようにsuffix形式で表示されることもあるため、2つの正規表現で両方に対応しています。

```go:superchat.go
var (
	prefixAmountRegex = regexp.MustCompile(`^([^\d\s,.\-]+)\s*([\d,]+(?:\.\d+)?)$`)
	suffixAmountRegex = regexp.MustCompile(`^([\d,]+(?:\.\d+)?)\s*([^\d\s,.\-]+)$`)
)

func parseAmount(text string) (currency string, amount float64, err error) {
	text = strings.TrimSpace(text)
	sym, numStr, ok := matchAmountPrefix(text)
	if !ok {
		sym, numStr, ok = matchAmountSuffix(text)
	}
	if !ok {
		return "", 0, fmt.Errorf("cannot parse: %q", text)
	}
	numStr = strings.ReplaceAll(numStr, ",", "")
	amount, err = strconv.ParseFloat(numStr, 64)
	if err != nil {
		return "", 0, fmt.Errorf("invalid number: %q", numStr)
	}
	currency, ok = symbolToCurrency[sym]
	if !ok {
		currency = sym
	}
	// ...
}
```

通貨シンボルとISOコードの対応表は `currencyDefs` として一元管理し、`init()` で `symbolToCurrency`（シンボル→コード）と `currencyToSymbol`（コード→シンボル）の逆引きマップを自動生成しています。

```go:currency.go
type currencyDef struct {
	Symbol      string
	ZeroDecimal bool
}

var currencyDefs = map[string]currencyDef{
	"USD": {"$", false},
	"EUR": {"€", false},
	"JPY": {"¥", true},
	"GBP": {"£", false},
	"KRW": {"₩", true},
	// ... 全16通貨
}

func init() {
	symbolToCurrency = make(map[string]string, len(currencyDefs))
	currencyToSymbol = make(map[string]string, len(currencyDefs))
	for code, def := range currencyDefs {
		symbolToCurrency[def.Symbol] = code
		currencyToSymbol[code] = def.Symbol
	}
}
```

Frankfurter APIから取得したレートで円換算してランキング表示しています。未知の通貨が含まれている場合は警告を表示し、JPY換算が不正確になる旨をユーザーに伝えます。

## 技術スタック

**外部ライブラリは [`golang.org/x/text`](https://pkg.go.dev/golang.org/x/text) のみ使用しています。**

| パッケージ | 用途 |
|-----------|------|
| `net/http` | 動画ページ取得・InnerTube APIへのPOST・為替レートAPI |
| `encoding/json` | APIレスポンスのパース |
| `regexp` | HTML内メタデータ・金額文字列の抽出 |
| `strconv` | 金額・タイムスタンプの数値変換 |
| `context` / `os/signal` | Ctrl+C によるgraceful shutdown |
| `net/url` | APIキーの安全なURLエンコード |
| `sort` | ランキングの降順ソート・通貨コードの辞書順表示 |
| `golang.org/x/text/width` | 全角文字の表示幅判定 |

ターミナル表示では日本語やハングルなどの全角文字が半角の2文字分の幅を占めるため、`golang.org/x/text/width` パッケージを使った表示幅計算でカラムの整列が崩れないようにしています。

## 使い方

```bash
go install github.com/ponyo877/supacha@latest
supacha "https://www.youtube.com/watch?v=XXXXXXXXXXX"
```

`watch?v=`、`youtu.be/`、`live/` のいずれの形式のURLにも対応しています。URLにはシェルの特殊文字（`?`、`&`）が含まれるため、ダブルクオーテーションで囲んでください。

## まとめ

- YouTubeの内部API `get_live_chat_replay` を使えばアーカイブ動画のチャットリプレイからスパチャデータを取得できる
- continuation tokenによるページングで全チャットを走査し、`liveChatPaidMessageRenderer` からスパチャの金額・ユーザ名・タイミングを抽出できる
- Frankfurter APIで配信日の為替レートを取得し、異なる通貨のスパチャも円換算で正確に比較できる
- 外部ライブラリは `golang.org/x/text` のみ、約1,300行（テスト除く、8ファイル）の実装に収まった

繰り返しになりますが、この手法はYouTubeの公式APIを経由しておらず、利用規約上はグレーな領域です。
YouTube側の仕様変更で動かなくなる可能性もあるため、あくまで技術的な実験・学習目的としてお使いください。

https://github.com/ponyo877/supacha
