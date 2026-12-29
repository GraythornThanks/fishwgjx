package main

import (
	"errors"
	"fmt"
	"math/rand/v2"
)

// Money is always in cents. The gold trading unit is 0.1 g, so even the
// smallest round-trip is exact. Shares are positions, never spendable tokens.
const (
	saveVersion  = 32
	maxPlayers   = 8
	baseSeats    = 4
	maxLeverage  = 3
	defaultSpeed = 1
	maxSpeed     = 15
	startCash    = 1_000_000
	rounds       = 3
	steps        = 8
	practiceMS   = 15_000
	officeMS     = 180_000
	breakMS      = 10_000
	history      = 20
	gold         = 3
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
var bots = [4]string{"小满", "阿鹅", "瓜瓜", "小白"}

type Instrument struct {
	Name, Symbol string
	Open, Cap    int
}

var assetsList = [4]Instrument{
	{"星河科技", "STAR", 4000, 100},
	{"海风航运", "WAVE", 8000, 50},
	{"青禾消费", "LEAF", 5000, 80},
	{"黄金", "GOLD", 1000, 0},
}

type Signal struct {
	News, Hint string
	bias       [4]int // basis points; never reveal a future quote
}

var news = [...]Signal{
	{"芯片订单增长", "科技偏强，黄金承压", [4]int{210, 25, 0, -35}},
	{"港口运力紧张", "航运偏强，消费承压", [4]int{-20, 185, -80, 0}},
	{"假日消费升温", "消费偏强，航运受益", [4]int{0, 60, 135, -20}},
	{"避险需求升温", "黄金偏强，科技承压", [4]int{-190, -90, -20, 80}},
	{"燃油价格回落", "航运偏强，黄金承压", [4]int{35, 175, 20, -50}},
	{"零售库存增加", "消费承压，科技偏强", [4]int{165, 0, -115, 20}},
	{"信贷环境收紧", "股票承压，黄金偏强", [4]int{-145, -95, -55, 70}},
	{"运输成本上升", "航运承压，消费偏强", [4]int{0, -170, 110, 25}},
}

type Quote [4]int
type Fill struct {
	MarginCall                     bool `json:",omitempty"`
	Leverage                       int  `json:",omitempty"`
	Loan                           int  `json:",omitempty"`
	Forced                         bool `json:",omitempty"`
	Step, Asset, Units, Price, Fee int
	Side                           string
}
type Wallet struct {
	Loans, Leverage [4]int
	Realized        int // net stock profits after trading fees, theft and purchases
	Cash            int
	Held, Cost      [4]int
	Seq             int
	Fills           []Fill
}
type Result struct {
	Raids  [maxPlayers]int
	Equity [maxPlayers]int
	Points [maxPlayers]int // half points keep ties exact
}
type Match struct {
	Floor                       Factory
	Number, Round, Step, Signal int
	Phase                       string
	Until                       int64
	Human, Confirmed            [maxPlayers]bool
	Books                       [maxPlayers]Wallet
	Quotes                      []Quote
	Score                       [maxPlayers]int
	Results                     []Result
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
	m.openRound(random)
	return m
}

func (m *Match) openRound(random draw) {
	m.Step = 0
	m.Floor = newFactory()
	m.Signal = random(len(news))
	for i := range m.Books {
		m.Books[i] = Wallet{Cash: startCash}
	}
	// Pre-open context is decorative history only. Each round opens at the
	// same prices, so the fixed share limits start at exactly 40% per stock.
	m.Quotes = make([]Quote, history)
	for i, a := range assetsList {
		p := a.Open
		for j := history - 1; j >= 0; j-- {
			m.Quotes[j][i] = p
			width := []int{210, 155, 105, 50}[i]
			p = p + (random(2*width+1)-width)*p/10000
		}
	}
}

// Practice is short; a shared desk leaves time for interruptions. An
// explicit vote by every human ends only the current trading window early.
func (m *Match) interval() int64 {
	count := 0
	for _, human := range m.Human {
		if human {
			count++
		}
	}
	if count == 1 {
		return practiceMS
	}
	return officeMS
}

func (m *Match) begin(now int64, speed int, human [maxPlayers]bool) {
	m.Human = human
	m.Floor.Last = now
	m.planBots(rand.IntN)
	m.Phase = "live"
	m.Until = now + m.interval()/int64(speed)
}
func (m *Match) prices() Quote { return m.Quotes[len(m.Quotes)-1] }
func (b *Wallet) value(q Quote) int {
	total := b.Cash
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
	if !between(asset, 0, gold) || !between(units, 1, 100000) {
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
	fill := Fill{Step: min(steps, step+1), Asset: asset, Units: units, Price: price, Fee: cost, Side: side, Leverage: leverage, Loan: loan}
	b.Fills = append([]Fill{fill}, b.Fills[:min(len(b.Fills), 11)]...)
	return nil
}

// Check every new quote, including the closing one, before scoring or
// accepting more orders. Only the affected position is liquidated.
func (m *Match) checkMargin() {
	q := m.prices()
	for i := range m.Books {
		b := &m.Books[i]
		for stock := range gold {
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

// Four permanent corner desks keep practice and small games unchanged.
// Secondary desks only participate when their owners ready up.
func (m *Match) active(id int) bool {
	return id >= 0 && id < maxPlayers && (id < baseSeats || m.Human[id])
}
func (m *Match) participants() int {
	n := 0
	for i := range m.Human {
		if m.active(i) {
			n++
		}
	}
	return n
}

func (m *Match) planBots(random draw) {
	for i, human := range m.Human {
		if !human && m.active(i) {
			m.automate(i, random)
		}
	}
}

// Bots rebalance using only public information, at the same quote and fees.
// Styles differ so that a practice match includes several recognizable risks.
func (m *Match) automate(id int, random draw) {
	b, q := &m.Books[id], m.prices()
	var target [4]int
	bias := news[m.Signal].bias
	switch id {
	case 0, 1:
		chosen := 0
		for i := 1; i < 4; i++ {
			if bias[i] > bias[chosen] {
				chosen = i
			}
		}
		if random(4) == 0 {
			chosen = random(4)
		}
		target[chosen] = min(400000/q[chosen], assetsList[chosen].Cap)
		if chosen == gold {
			target[gold] = 600000 / q[gold]
		}
	case 2:
		target = [4]int{25, 15, 65, 200}
	case 3:
		previous := m.Quotes[len(m.Quotes)-2]
		for i := range gold {
			if q[i] > previous[i] {
				target[i] = assetsList[i].Cap * 2 / 3
			}
		}
		if bias[gold] > 0 {
			target[gold] = 300000 / q[gold]
		}
	}
	if target[0]+target[1]+target[2] == 0 {
		target[id%3] = 12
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

// Every pair of active desks shares one point. Empty desks never affect rank.
func (m *Match) settle() {
	var r Result
	q := m.prices()
	for i := range m.Books {
		if m.active(i) {
			r.Equity[i] = m.Books[i].value(q)
		}
	}
	for i, v := range r.Equity {
		if !m.active(i) {
			continue
		}
		for j, u := range r.Equity {
			if i == j || !m.active(j) {
				continue
			}
			if v > u {
				r.Points[i] += 2
			} else if v == u {
				r.Points[i]++
			}
		}
		r.Raids[i] = m.Floor.Agents[i].hits()
		r.Points[i] += 2 * r.Raids[i]
		m.Score[i] += r.Points[i]
	}
	m.Results = append(m.Results, r)
}

// A match lasts at most 26 transitions, including breaks. A late client
// cannot submit a trade against a stale price, even after a long suspension.
func (m *Match) advance(now int64, speed int, random draw) bool {
	changed := false
	for m.Until > 0 && now >= m.Until {
		changed = true
		m.Confirmed = [maxPlayers]bool{}
		if m.Phase == "break" {
			m.Round++
			m.openRound(random)
			m.begin(m.Until, speed, m.Human)
			continue
		}
		m.walk(m.Until)
		q := m.prices()
		common := random(201) - 100
		for i, p := range q {
			width := []int{480, 360, 235, 92}[i]
			market := common
			if i == gold {
				market = -common / 3
			}
			bps := news[m.Signal].bias[i] + market + random(width*2+1) - width
			q[i] = p + (p*bps)/10000
		}
		m.Quotes = append(m.Quotes, q)
		m.Step++
		m.checkMargin()
		if m.Step == steps {
			m.settle()
			if m.Round == rounds {
				m.Phase = "done"
				m.Until = 0
			} else {
				m.Phase = "break"
				m.Until += breakMS / int64(speed)
			}
		} else {
			m.Signal = (m.Signal + 1 + random(len(news)-1)) % len(news)
			m.Until += m.interval() / int64(speed)
			m.planBots(random)
		}
	}
	if m.Phase == "live" {
		m.walk(now)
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
	if m.Phase == "live" && m.Floor.Last <= 0 {
		return errors.New("缺少工厂时钟")
	}
	if w.Version != saveVersion || !between(w.Speed, 1, maxSpeed) || m.Number < 1 || !between(m.Round, 1, rounds) ||
		!between(m.Step, 0, steps) || !between(m.Signal, 0, len(news)-1) || len(m.Quotes) != history+m.Step {
		return errors.New("行情存档异常")
	}
	switch m.Phase {
	case "waiting":
		if m.Until != 0 || m.Round != 1 || m.Step != 0 {
			return errors.New("等候状态异常")
		}
	case "live":
		if m.Until <= 0 || m.Step >= steps {
			return errors.New("交易状态异常")
		}
	case "break":
		if m.Until <= 0 || m.Step != steps || m.Round >= rounds {
			return errors.New("结算状态异常")
		}
	case "done":
		if m.Until != 0 || m.Step != steps || m.Round != rounds {
			return errors.New("终场状态异常")
		}
	default:
		return errors.New("未知比赛阶段")
	}
	completed := m.Round - 1
	if m.Step == steps {
		completed++
	}
	if len(m.Results) != completed {
		return errors.New("成绩记录异常")
	}
	nActive := m.participants()
	var scores [maxPlayers]int
	for _, r := range m.Results {
		sum := 0
		for i, n := range r.Points {
			if !m.active(i) {
				if n != 0 || r.Equity[i] != 0 || r.Raids[i] != 0 {
					return errors.New("空工位不应参与计分")
				}
				continue
			}
			if !between(r.Raids[i], 0, nActive-1) || !between(n-2*r.Raids[i], 0, 2*(nActive-1)) || r.Equity[i] <= 0 {
				return errors.New("结算记录异常")
			}
			scores[i] += n
			sum += n - 2*r.Raids[i]
		}
		if sum != nActive*(nActive-1) {
			return errors.New("局分合计异常")
		}
	}
	if scores != m.Score {
		return errors.New("总分异常")
	}
	for _, q := range m.Quotes {
		for _, p := range q {
			if !between(p, 1, 100000) {
				return errors.New("报价异常")
			}
		}
	}
	for i, b := range m.Books {
		for other, hit := range m.Floor.Agents[i].Raided {
			if hit && (!m.active(i) || !m.active(other)) {
				return errors.New("无效的工位入侵记录")
			}
		}
		if m.Confirmed[i] && (!m.Human[i] || m.Phase != "live") {
			return errors.New("确认状态异常")
		}
		if m.Human[i] && !w.claimed(i) || !between(b.Cash, 0, 100_000_000) || len(b.Fills) > 12 || b.Seq < 0 {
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
