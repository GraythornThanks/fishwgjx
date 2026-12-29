package main

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"time"
)

// Money is always in cents. The gold trading unit is 0.1 g, so even the
// smallest round-trip is exact. Shares are positions, never spendable tokens.
const (
	saveVersion  = 34
	maxPlayers   = 8
	baseSeats    = 4
	maxLeverage  = 3
	defaultSpeed = 1
	maxSpeed     = 15
	startCash    = 1_000_000
	practiceMS   = 15_000
	officeMS     = 180_000
	maxQuotes    = 40
	dividendCap  = 54000
	dividendUnit = 2_000 * 3_600_000
	history      = 20
	gold         = 3 // Stable index for existing holdings and trade receipts.
	assetCount   = 9
)

func between(v, low, high int) bool { return low <= v && v <= high }

type World struct {
	Version, Speed     int
	Accounts           [maxPlayers]account
	RegistrationClosed bool
	Players            [maxPlayers]Player
	Market             Match
}
type Player struct{ Name string }

var corners = [maxPlayers]string{"西北", "东北", "西南", "东南", "西北副位", "东北副位", "西南副位", "东南副位"}
var bots = [maxPlayers]string{"小满", "阿鹅", "瓜瓜", "小白", "豆包", "阿栗", "团子", "小麦"}

type Instrument struct {
	Name, Symbol string
	Open, Cap    int
}

// Company names and tickers identify the instruments. Opening prices,
// headlines and all subsequent quotes belong exclusively to the game.
const stockBudget = startCash * 40 / 100

func stock(name, symbol string, price int) Instrument {
	return Instrument{name, symbol, price, stockBudget / price}
}

var assetsList = [assetCount]Instrument{
	stock("英特尔", "INTC", 4000),
	stock("美国银行", "BAC", 5000),
	stock("福特汽车", "F", 1600),
	{"黄金", "GOLD", 1200, 0}, // $120 per gram, quoted in tenths
	stock("苹果", "AAPL", 20000),
	stock("微软", "MSFT", 40000),
	stock("英伟达", "NVDA", 16000),
	stock("特斯拉", "TSLA", 25000),
	stock("可口可乐", "KO", 6250),
}

type Quote [assetCount]int

type Signal struct {
	News, Hint string
	bias       Quote // basis points; never reveal a future quote
}

// Same column order as assetsList. Gold remains at index 3 for v30–32 saves.
var volatility = Quote{420, 255, 320, 92, 300, 285, 480, 510, 170}

var news = [...]Signal{
	{"芯片订单增长", "英特尔、英伟达偏强", Quote{175, 0, 0, -35, 20, 40, 210, 0, 0}},
	{"贷款需求回升", "美国银行偏强，黄金承压", Quote{0, 175, 45, -30, 0, 0, 0, 25, 0}},
	{"燃油价格回落", "福特偏强，特斯拉承压", Quote{0, 0, 180, 0, 0, 0, 0, -95, 30}},
	{"避险需求升温", "黄金偏强，芯片股承压", Quote{-155, -70, -20, 80, -30, -30, -180, -65, 25}},
	{"手机换机潮", "苹果偏强，芯片股受益", Quote{65, 0, 0, -15, 190, 0, 45, 0, 0}},
	{"云服务扩容", "微软、英伟达偏强", Quote{55, 0, 0, -15, 0, 160, 130, 0, 0}},
	{"电池成本下降", "特斯拉、福特偏强", Quote{0, 0, 90, 0, 0, 0, 0, 220, 0}},
	{"夏季饮料热销", "可口可乐偏强", Quote{0, 0, 0, 0, 0, 0, 0, 0, 125}},
	{"信贷环境收紧", "银行、汽车承压，黄金偏强", Quote{-30, -145, -135, 70, -30, -20, -55, -185, 25}},
	{"数据中心推迟采购", "芯片股、微软承压", Quote{-145, 0, 0, 35, 0, -115, -195, 0, 30}},
}

type Fill struct {
	MarginCall                     bool `json:",omitempty"`
	Leverage                       int  `json:",omitempty"`
	Loan                           int  `json:",omitempty"`
	Forced                         bool `json:",omitempty"`
	Step, Asset, Units, Price, Fee int
	Side                           string
}
type Wallet struct {
	Pending, Banked   int // Uncollected dividends and the unspent, collected portion of cash.
	YieldAt, Fraction int64
	Loans, Leverage   [assetCount]int
	Realized          int // net stock profits after trading fees, theft and purchases
	Cash              int
	Held, Cost        [assetCount]int
	Seq               int
	Fills             []Fill
}
type Match struct {
	Practice                    bool `json:"-"`
	DayStart                    int64
	Opening                     [maxPlayers]int
	Floor                       Factory
	Number, Round, Step, Signal int
	Phase                       string
	Until                       int64
	Human                       [maxPlayers]bool
	Books                       [maxPlayers]Wallet
	Quotes                      []Quote
}
type Order struct {
	Leverage                              int
	To                                    *int
	Serial, Target                        int
	Item                                  string
	Kind, Side                            string
	Number, Round, Step, Seq, Seat, Units int
	Asset                                 *int
}
type draw func(int) int

func newWorld() *World {
	w := &World{Version: saveVersion, Speed: defaultSpeed}
	for i, name := range corners {
		w.Players[i].Name = name
	}
	w.Market = newMatch(1, rand.IntN)
	return w
}

func newMatch(number int, random draw) Match {
	m := Match{Number: number, Round: 1, Phase: "waiting"}

	m.Floor = newFactory()
	m.Signal = random(len(news))
	for i := range m.Books {
		m.Books[i] = Wallet{Cash: startCash}
	}
	// Pre-open context is decorative history only. Each new market starts at the
	// same prices, so the fixed share limits start at exactly 40% per stock.
	m.Quotes = make([]Quote, history)
	for i, a := range assetsList {
		p := a.Open
		for j := history - 1; j >= 0; j-- {
			m.Quotes[j][i] = p
			width := volatility[i] / 2
			p = p + (random(2*width+1)-width)*p/10000
		}
	}
	return m
}

func (m *Match) interval() int64 {
	if m.Practice {
		return practiceMS
	}
	return officeMS
}

func (m *Match) begin(now int64, speed int, human [maxPlayers]bool) {
	m.Human = human
	m.Floor.Last = now
	for i := range m.Books {
		m.Books[i].YieldAt = now
	}
	m.newDay(dayStart(now))
	m.planBots(rand.IntN)
	m.Phase = "live"
	m.Until = now + m.interval()/int64(speed)
}

// A new user takes the slot, never the bot's portfolio. Logging back in
// must leave the entire human portfolio and protection timer untouched.
func (m *Match) occupy(i int, now int64) {
	if m.Human[i] {
		return
	}
	m.Human[i] = true
	m.Opening[i] = startCash
	m.Books[i] = Wallet{Cash: startCash, YieldAt: now}
	a := &m.Floor.Agents[i]
	*a = Runner{SafeUntil: a.SafeUntil, Cell: spawn[i]}
}

func dayStart(ms int64) int64 {
	t := time.UnixMilli(ms).In(officeZone)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, officeZone).UnixMilli()
}

func (m *Match) newDay(start int64) {
	m.DayStart = start
	for i := range m.Books {
		m.Opening[i] = m.Books[i].value(m.prices())
		a := &m.Floor.Agents[i]
		a.Raided = [maxPlayers]bool{}
		a.Installed = a.Locked
	}
}

// Twice the eligible principal in cents. Use the smaller of the share
// reference basis and the player's funded cost, excluding borrowed money.
func (b *Wallet) weight() int64 {
	base := 0
	for i, n := range b.Held {
		if i != gold && n > 0 {
			// Remove the 0.1% fee from basis before deducting financing.
			funded := max(0, b.Cost[i]*1000/1001-b.Loans[i])
			base += min(n*assetsList[i].Open/max(1, b.Leverage[i]), funded)
		}
	}
	return int64(min(base, 500000) + min(base, 1000000))
}

// Carry sub-cent amounts across trades and restarts. Using wall time here
// keeps dividends independent of quote speed and client polling frequency.
func (b *Wallet) accrue(now int64) {
	if now <= b.YieldAt {
		return
	}
	if b.YieldAt > 0 && b.Pending < dividendCap {
		// Limit the product to the time needed to fill the dividend cap.
		weight := b.weight()
		if weight > 0 {
			elapsed := min(now-b.YieldAt, (dividendCap*dividendUnit)/weight+1)
			total := b.Fraction + elapsed*weight
			b.Pending = min(dividendCap, b.Pending+int(total/dividendUnit))
			b.Fraction = total % dividendUnit
			if b.Pending == dividendCap {
				b.Fraction = 0
			}
		}
	}
	b.YieldAt = now
}

func (m *Match) accrue(now int64) {
	for i := range m.Books {
		m.Books[i].accrue(now)
	}
}

func (m *Match) prices() Quote { return m.Quotes[len(m.Quotes)-1] }
func (b *Wallet) value(q Quote) int {
	total := b.Cash + b.Pending
	for i, n := range b.Held {
		total += q[i]*n - b.Loans[i]
	}
	return total
}
func fee(asset, amount int) int {
	if asset == gold {
		return 0
	}
	return (amount + 999) / 1000
}

func (b *Wallet) trade(q Quote, step, asset, units int, side string) error {
	return b.order(q, step, asset, units, side, 1)
}

// Each stock has a single financing rate until sold out. The loan pays the
// broker directly and is never credited to the spendable dollar balance.
func (b *Wallet) order(q Quote, step, asset, units int, side string, leverage int) error {
	if !between(asset, 0, assetCount-1) || !between(units, 1, 100000) {
		return errors.New("请选择品种和有效数量")
	}
	if leverage == 0 {
		leverage = 1
	} // earlier clients send an unleveraged order
	if !between(leverage, 1, maxLeverage) || asset == gold && leverage != 1 {
		return errors.New("股票支持 1 至 3 倍杠杆，黄金仅支持现货")
	}
	price := q[asset]
	amount := price * units
	cost := fee(asset, amount)
	held := b.Held[asset]
	loan := 0
	switch side {
	case "buy":
		if held > 0 && leverage != max(1, b.Leverage[asset]) {
			return errors.New("请先清仓，再更换这只股票的杠杆")
		}
		if asset == gold && held+units > 100000 {
			return errors.New("最多持有 10,000 克黄金")
		}
		if cap := assetsList[asset].Cap * leverage; cap > 0 && units+held > cap {
			return fmt.Errorf("当前杠杆下最多持有 %d 股", cap)
		}
		margin := (amount + leverage - 1) / leverage
		if margin+cost > b.Cash {
			return errors.New("可用美元不足")
		}
		loan = amount - margin
		b.Held[asset] += units
		b.Cost[asset] += amount + cost
		b.Cash -= margin + cost
		b.Loans[asset] += loan
		b.Leverage[asset] = leverage
	case "sell":
		if units > held {
			return errors.New("可卖数量不足")
		}
		leverage = max(1, b.Leverage[asset])
		// Apportion both debt and basis on every exit, including a raid.
		// The final sale consumes all rounding remainders.
		loan = b.Loans[asset] * units / held
		basis := b.Cost[asset] * units / held
		b.Cost[asset] -= basis
		b.Loans[asset] -= loan
		b.Held[asset] -= units
		if b.Held[asset] == 0 {
			b.Leverage[asset] = 0
		}
		// Positions are isolated. Even a gap cannot consume other assets.
		proceeds := max(0, amount-cost-loan)
		b.Cash += proceeds
		if asset != gold {
			b.Realized += proceeds - (basis - loan)
		}
	default:
		return errors.New("请选择买入或卖出")
	}
	b.Seq++
	fill := Fill{Step: step + 1, Asset: asset, Units: units, Price: price, Fee: cost, Side: side, Leverage: leverage, Loan: loan}
	b.Fills = append([]Fill{fill}, b.Fills[:min(len(b.Fills), 11)]...)
	return nil
}

// Check every new quote before
// accepting more orders. Only the affected position is liquidated.
func (m *Match) checkMargin() {
	q := m.prices()
	for i := range m.Books {
		b := &m.Books[i]
		for stock := range assetsList {
			debt := b.Loans[stock]
			if debt == 0 {
				continue
			}
			gross := q[stock] * b.Held[stock]
			remaining := gross - fee(stock, gross) - debt
			if 2*remaining > b.Cost[stock]-debt {
				continue
			}
			if err := b.trade(q, m.Step, stock, b.Held[stock], "sell"); err != nil {
				continue
			}
			b.Fills[0].MarginCall = true
			m.Floor.Agents[i].note(assetsList[stock].Name + "保证金不足，已自动平仓。")
		}
	}
}

func (m *Match) active(id int) bool {
	return id >= 0 && id < maxPlayers
}

func (m *Match) planBots(random draw) {
	for i, human := range m.Human {
		if !human {
			m.automate(i, random)
		}
	}
}

// Bots rebalance using only public information, at the same quote and fees.
// Styles differ so that a practice match includes several recognizable risks.
func (m *Match) automate(id int, random draw) {
	b, q := &m.Books[id], m.prices()
	var target [assetCount]int
	bias := news[m.Signal].bias
	// Each strategy allocates a dollar budget. A $400 stock must not
	// consume ten times as much of a bot's capital as a $40 stock.
	allocate := func(i, budget int) {
		target[i] = budget / q[i]
		if i != gold {
			target[i] = min(target[i], assetsList[i].Cap)
		}
	}
	switch id {
	case 0, 1:
		chosen := 0
		for i := range bias {
			if bias[i] > bias[chosen] {
				chosen = i
			}
		}
		if random(4) == 0 {
			chosen = random(assetCount)
		}
		allocate(chosen, stockBudget)
	case 2:
		for i := range target {
			allocate(i, startCash/(assetCount+1))
		}
	case 3:
		previous := m.Quotes[len(m.Quotes)-2]
		for i := range target {
			if q[i] > previous[i] {
				allocate(i, startCash/(assetCount+1))
			}
		}
	case 4:
		// Buy the stock furthest below its opening price.
		pick := 0
		for i, asset := range assetsList {
			if i != gold && q[i]*assetsList[pick].Open < q[pick]*asset.Open {
				pick = i
			}
		}
		allocate(pick, stockBudget*3/4)
	case 5:
		// Defensive stocks and a larger gold position on risk-off news.
		allocate(1, 140000)
		allocate(8, 240000)
		allocate(gold, 120000)
		if bias[gold] > 0 {
			allocate(gold, 490000)
		}
	case 6:
		for i, tilt := range bias {
			if tilt > 0 {
				allocate(i, 200000)
			} else if tilt == 0 && i != gold {
				allocate(i, 35000)
			}
		}
	case 7:
		// Build and unwind positions over a repeating cycle.
		stage := m.Step / 10 % 8
		for i := range target {
			if i != gold {
				allocate(i, 26000*min(stage+1, 8-stage))
			}
		}
	}
	hasStock := false
	for i, units := range target {
		hasStock = hasStock || i != gold && units > 0
	}
	if !hasStock {
		allocate(0, 50000)
	}
	for i, n := range target {
		if d := b.Held[i] - n; d > 0 {
			_ = b.trade(q, m.Step, i, d, "sell")
		}
	}
	for i, n := range target {
		if d := n - b.Held[i]; d > 0 {
			d = min(d, b.Cash*1000/(q[i]*1001))
			if d > 0 {
				_ = b.trade(q, m.Step, i, d, "buy")
			}
		}
	}
}

// Only the daily comparison resets. Midnight belongs to the new day,
// including a quote that lands exactly on the boundary.
func (m *Match) settleTime(now int64) bool {
	rollover := now >= m.DayStart+86400000
	if rollover {
		start := dayStart(now)
		m.accrue(start)
		m.newDay(start)
	}
	m.accrue(now)
	return rollover
}

// Keep a bounded tape. Replay missed quotes at their scheduled times so
// margin calls and dividends agree with running the server continuously.
func (m *Match) advance(now int64, speed int, random draw) bool {
	if m.Until == 0 {
		return false
	}
	changed := false
	interval := m.interval() / int64(speed)
	// After a very long outage, retain the last price during the excess
	// time and still credit that whole span before replaying recent prices.
	const maxReplay = 7 * 24 * 60 / 3
	if missed := (now-m.Until)/interval + 1; missed > maxReplay {
		m.Step += int(missed - maxReplay)
		m.Until += (missed - maxReplay) * interval
	}
	for now >= m.Until {
		changed = true
		m.settleTime(m.Until)
		q := m.prices()
		common := random(201) - 100
		for i, p := range q {
			width := volatility[i]
			market := common
			if i == gold {
				market = -common / 3
			}
			bps := news[m.Signal].bias[i] + market + random(width*2+1) - width
			ref := assetsList[i].Open
			// A light pull towards the reference price limits long-term drift.
			delta := (p*bps + (ref-p)*800) / 40000
			q[i] = min(ref*165/100, max(ref*55/100, p+delta))
		}
		m.Quotes = append(m.Quotes, q)
		if len(m.Quotes) > maxQuotes {
			m.Quotes = m.Quotes[1:]
		}
		m.Step++
		m.checkMargin()
		m.Signal = (m.Signal + 1 + random(len(news)-1)) % len(news)
		m.Until += interval
		if m.Step%10 == 0 || m.Practice {
			m.planBots(random)
		}
	}
	changed = m.settleTime(now) || changed
	m.walk(now)
	for i := range m.Floor.Agents {
		a := &m.Floor.Agents[i]
		if a.SafeUntil > 0 && now >= a.SafeUntil {
			a.SafeUntil = 0
			m.Floor.Rev++
			changed = true
		}
	}
	return changed
}

func (w *World) validate() error {
	if err := w.checkAccounts(); err != nil {
		return err
	}
	m := &w.Market
	if err := m.Floor.validate(); err != nil {
		return err
	}
	if w.Version != saveVersion || !between(w.Speed, 1, maxSpeed) || m.Number < 1 || m.Round < 1 ||
		m.Step < 0 || !between(m.Signal, 0, len(news)-1) || !between(len(m.Quotes), history, maxQuotes) {
		return errors.New("行情存档异常")
	}
	if m.Phase != "live" || m.Until <= 0 || m.Floor.Last <= 0 || m.DayStart != dayStart(m.DayStart) {
		return errors.New("市场时钟异常")
	}
	if err := m.validateQuotes(); err != nil {
		return err
	}
	for i, b := range m.Books {
		if !between(b.Pending, 0, dividendCap) || b.Banked < 0 || b.YieldAt <= 0 || b.Fraction < 0 || b.Fraction >= dividendUnit {
			return errors.New("持仓分红异常")
		}
		if m.Human[i] != w.claimed(i) || b.Cash < 0 || len(b.Fills) > 12 || b.Seq < 0 {
			return errors.New("交易账户异常")
		}
		for j, n := range b.Held {
			l, loan := b.Leverage[j], b.Loans[j]
			if !between(l, 0, maxLeverage) || loan < 0 || (l > 1) != (loan > 0) || j == gold && l > 1 || n == 0 && (loan != 0 || l != 0) || n > 0 && b.Cost[j] <= loan {
				return errors.New("融资记录异常")
			}
			if !between(n, 0, 100000) || j != gold && n > assetsList[j].Cap*max(1, l) || b.Cost[j] < 0 || n == 0 && b.Cost[j] != 0 {
				return errors.New("持仓异常")
			}
		}
	}
	return nil
}

func (m *Match) validateQuotes() error {
	for _, q := range m.Quotes {
		for _, p := range q {
			if !between(p, 1, 100000) {
				return errors.New("报价异常")
			}
		}
	}
	return nil
}
