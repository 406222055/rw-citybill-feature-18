package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type OrderStatus string

const (
	StatusDraft       OrderStatus = "draft"
	StatusSettled     OrderStatus = "settled"
	StatusPartialPaid OrderStatus = "partial_paid"
	StatusPaid        OrderStatus = "paid"
	StatusCancelled   OrderStatus = "cancelled"
)

type Order struct {
	ID               string      `json:"id"`
	OrderNo          string      `json:"orderNo"`
	CustomerName     string      `json:"customerName"`
	Origin           string      `json:"origin"`
	Destination      string      `json:"destination"`
	VehicleType      string      `json:"vehicleType"`
	DistanceKM       float64     `json:"distanceKm"`
	WeightKG         float64     `json:"weightKg"`
	Urgent           bool        `json:"urgent"`
	Remark           string      `json:"remark"`
	BaseFee          int         `json:"baseFee"`
	DistanceFee      int         `json:"distanceFee"`
	WeightFee        int         `json:"weightFee"`
	UrgentFee        int         `json:"urgentFee"`
	TotalFee         int         `json:"totalFee"`
	Status           OrderStatus `json:"status"`
	SettlementID     string      `json:"settlementId,omitempty"`
	CreatedAt        time.Time   `json:"createdAt"`
	SettledAt        *time.Time  `json:"settledAt,omitempty"`
	PaidAt           *time.Time  `json:"paidAt,omitempty"`
	CancelledAt      *time.Time  `json:"cancelledAt,omitempty"`
	PaymentMethod    string      `json:"paymentMethod,omitempty"`
	SettlementRemark string      `json:"settlementRemark,omitempty"`
	ReceivedFee      int         `json:"receivedFee"`
	UnreceivedFee    int         `json:"unreceivedFee"`
	PaymentCount     int         `json:"paymentCount"`
}

type Settlement struct {
	ID            string          `json:"id"`
	SettlementNo  string          `json:"settlementNo"`
	OrderID       string          `json:"orderId"`
	OrderNo       string          `json:"orderNo"`
	CustomerName  string          `json:"customerName"`
	ReceivableFee int             `json:"receivableFee"`
	ReceivedFee   int             `json:"receivedFee"`
	UnreceivedFee int             `json:"unreceivedFee"`
	Status        string          `json:"status"`
	CreatedAt     time.Time       `json:"createdAt"`
	PaidAt        *time.Time      `json:"paidAt,omitempty"`
	PaymentMethod string          `json:"paymentMethod,omitempty"`
	Remark        string          `json:"remark,omitempty"`
	Payments      []PaymentRecord `json:"payments,omitempty"`
	PaymentCount  int             `json:"paymentCount"`
}

type PaymentRecord struct {
	ID            string    `json:"id"`
	SettlementID  string    `json:"settlementId"`
	OrderID       string    `json:"orderId"`
	Amount        int       `json:"amount"`
	PaymentMethod string    `json:"paymentMethod"`
	PaymentDate   time.Time `json:"paymentDate"`
	PaymentIndex  int       `json:"paymentIndex"`
	CreatedAt     time.Time `json:"createdAt"`
}

type AuditLog struct {
	ID        string    `json:"id"`
	OrderID   string    `json:"orderId"`
	Action    string    `json:"action"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"createdAt"`
}

type StoreData struct {
	Orders         []Order         `json:"orders"`
	Settlements    []Settlement    `json:"settlements"`
	AuditLogs      []AuditLog      `json:"auditLogs"`
	PaymentRecords []PaymentRecord `json:"paymentRecords"`
}

type App struct {
	mu       sync.Mutex
	dataFile string
	data     StoreData
}

type createOrderRequest struct {
	CustomerName string  `json:"customerName"`
	Origin       string  `json:"origin"`
	Destination  string  `json:"destination"`
	VehicleType  string  `json:"vehicleType"`
	DistanceKM   float64 `json:"distanceKm"`
	WeightKG     float64 `json:"weightKg"`
	Urgent       bool    `json:"urgent"`
	Remark       string  `json:"remark"`
}

type settleRequest struct {
	Remark string `json:"remark"`
}

type recordPaymentRequest struct {
	Amount        int    `json:"amount"`
	PaymentMethod string `json:"paymentMethod"`
	PaymentDate   string `json:"paymentDate"`
}

func main() {
	dataFile := os.Getenv("CITY_BILLING_DATA")
	if dataFile == "" {
		dataFile = filepath.Join(".", "data.json")
	}

	app := &App{dataFile: dataFile}
	if err := app.load(); err != nil {
		log.Fatalf("load data: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/overview", app.handleOverview)
	mux.HandleFunc("/api/orders", app.handleOrders)
	mux.HandleFunc("/api/orders/", app.handleOrderAction)
	mux.HandleFunc("/api/settlements", app.handleSettlements)
	mux.HandleFunc("/api/audit-logs", app.handleAuditLogs)

	exePath, err := os.Executable()
	if err != nil {
		log.Fatalf("resolve executable path: %v", err)
	}
	frontendDir := filepath.Clean(filepath.Join(filepath.Dir(exePath), "..", "frontend"))
	mux.Handle("/", http.FileServer(http.Dir(frontendDir)))

	addr := "127.0.0.1:8328"
	log.Printf("city billing service listening on http://%s", addr)
	if err := http.ListenAndServe(addr, withCORS(mux)); err != nil {
		log.Fatal(err)
	}
}

func (a *App) load() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	content, err := os.ReadFile(a.dataFile)
	if errors.Is(err, os.ErrNotExist) {
		now := time.Now()
		a.data = StoreData{
			Orders: []Order{
				newSeedOrder("ORD-20260619-001", "星河便利店", "成都高新区仓", "天府三街门店", "van", 18.4, 320, false, now.Add(-3*time.Hour)),
				newSeedOrder("ORD-20260619-002", "锦城生鲜", "龙泉分拨中心", "春熙路前置仓", "truck", 31.2, 860, true, now.Add(-90*time.Minute)),
			},
			Settlements:    []Settlement{},
			AuditLogs:      []AuditLog{},
			PaymentRecords: []PaymentRecord{},
		}
		for i := range a.data.Orders {
			a.data.Orders[i].ID = newID("ord")
			a.data.AuditLogs = append(a.data.AuditLogs, AuditLog{
				ID:        newID("log"),
				OrderID:   a.data.Orders[i].ID,
				Action:    "seed",
				Message:   "初始化演示订单",
				CreatedAt: a.data.Orders[i].CreatedAt,
			})
		}
		return a.saveLocked()
	}
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(content))) == 0 {
		a.data = StoreData{}
		return nil
	}
	return json.Unmarshal(content, &a.data)
}

func newSeedOrder(orderNo, customer, origin, destination, vehicle string, distance, weight float64, urgent bool, createdAt time.Time) Order {
	order := Order{
		OrderNo:      orderNo,
		CustomerName: customer,
		Origin:       origin,
		Destination:  destination,
		VehicleType:  vehicle,
		DistanceKM:   distance,
		WeightKG:     weight,
		Urgent:       urgent,
		Status:       StatusDraft,
		CreatedAt:    createdAt,
		Remark:       "种子演示数据",
	}
	applyPricing(&order)
	return order
}

func (a *App) handleOverview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	var totalOrders, draftOrders, settledOrders, partialPaidOrders, paidOrders, cancelledOrders int
	var receivable, paid, partialReceived int
	for _, order := range a.data.Orders {
		totalOrders++
		switch order.Status {
		case StatusDraft:
			draftOrders++
			receivable += order.TotalFee
		case StatusSettled:
			settledOrders++
			receivable += order.TotalFee
		case StatusPartialPaid:
			partialPaidOrders++
			receivable += order.UnreceivedFee
			partialReceived += order.ReceivedFee
		case StatusPaid:
			paidOrders++
			paid += order.TotalFee
		case StatusCancelled:
			cancelledOrders++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"totalOrders":        totalOrders,
		"draftOrders":        draftOrders,
		"settledOrders":      settledOrders,
		"partialPaidOrders":  partialPaidOrders,
		"paidOrders":         paidOrders,
		"cancelledOrders":    cancelledOrders,
		"receivableFee":      receivable,
		"paidFee":            paid,
		"partialReceivedFee": partialReceived,
	})
}

func (a *App) handleOrders(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.mu.Lock()
		orders := append([]Order(nil), a.data.Orders...)
		a.mu.Unlock()
		sort.Slice(orders, func(i, j int) bool {
			return orders[i].CreatedAt.After(orders[j].CreatedAt)
		})
		writeJSON(w, http.StatusOK, orders)
	case http.MethodPost:
		var req createOrderRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "请求体不是有效 JSON")
			return
		}
		order, err := buildOrder(req)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		a.mu.Lock()
		a.data.Orders = append(a.data.Orders, order)
		a.appendAuditLocked(order.ID, "create", "创建订单并完成自动计费")
		err = a.saveLocked()
		a.mu.Unlock()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "保存订单失败")
			return
		}
		writeJSON(w, http.StatusCreated, order)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *App) handleOrderAction(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/orders/"), "/")
	if len(parts) != 2 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	id, action := parts[0], parts[1]
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	switch action {
	case "settle":
		var req settleRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		a.settleOrder(w, id, req.Remark)
	case "record-payment":
		var req recordPaymentRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "请求体不是有效 JSON")
			return
		}
		a.recordPayment(w, id, req)
	case "cancel":
		a.cancelOrder(w, id)
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func (a *App) settleOrder(w http.ResponseWriter, orderID, remark string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := a.findOrderIndex(orderID)
	if idx < 0 {
		writeError(w, http.StatusNotFound, "订单不存在")
		return
	}
	order := &a.data.Orders[idx]
	if order.Status != StatusDraft {
		writeError(w, http.StatusConflict, "只有待结算订单可以生成结算单")
		return
	}
	now := time.Now()
	settlement := Settlement{
		ID:            newID("set"),
		SettlementNo:  nextBizNo("SET"),
		OrderID:       order.ID,
		OrderNo:       order.OrderNo,
		CustomerName:  order.CustomerName,
		ReceivableFee: order.TotalFee,
		ReceivedFee:   0,
		UnreceivedFee: order.TotalFee,
		Status:        "unpaid",
		CreatedAt:     now,
		Remark:        strings.TrimSpace(remark),
		PaymentCount:  0,
	}
	order.Status = StatusSettled
	order.SettlementID = settlement.ID
	order.SettledAt = &now
	order.SettlementRemark = settlement.Remark
	order.ReceivedFee = 0
	order.UnreceivedFee = order.TotalFee
	order.PaymentCount = 0
	a.data.Settlements = append(a.data.Settlements, settlement)
	a.appendAuditLocked(order.ID, "settle", "生成结算单 "+settlement.SettlementNo)

	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存结算单失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"order": order, "settlement": settlement})
}

func (a *App) recordPayment(w http.ResponseWriter, orderID string, req recordPaymentRequest) {
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := a.findOrderIndex(orderID)
	if idx < 0 {
		writeError(w, http.StatusNotFound, "订单不存在")
		return
	}
	order := &a.data.Orders[idx]
	if order.Status != StatusSettled && order.Status != StatusPartialPaid {
		writeError(w, http.StatusConflict, "只有待收款或部分到款的订单可以登记收款")
		return
	}
	if req.Amount <= 0 {
		writeError(w, http.StatusBadRequest, "到款金额必须大于 0")
		return
	}
	paymentMethod := strings.TrimSpace(req.PaymentMethod)
	if paymentMethod == "" {
		writeError(w, http.StatusBadRequest, "请选择收款方式")
		return
	}

	var paymentDate time.Time
	var err error
	if req.PaymentDate != "" {
		paymentDate, err = time.ParseInLocation("2006-01-02", req.PaymentDate, time.Local)
		if err != nil {
			writeError(w, http.StatusBadRequest, "到账日期格式错误，请使用 YYYY-MM-DD")
			return
		}
	} else {
		paymentDate = time.Now()
	}

	var settlement *Settlement
	for i := range a.data.Settlements {
		if a.data.Settlements[i].ID == order.SettlementID {
			settlement = &a.data.Settlements[i]
			break
		}
	}
	if settlement == nil {
		writeError(w, http.StatusNotFound, "结算单不存在")
		return
	}

	existingPayments := a.findPaymentsBySettlement(settlement.ID)
	sort.Slice(existingPayments, func(i, j int) bool {
		return existingPayments[i].CreatedAt.Before(existingPayments[j].CreatedAt)
	})
	paymentIndex := len(existingPayments) + 1

	newReceived := settlement.ReceivedFee + req.Amount
	unreceived := settlement.ReceivableFee - newReceived

	if newReceived > settlement.ReceivableFee {
		overAmount := newReceived - settlement.ReceivableFee
		writeError(w, http.StatusBadRequest,
			fmt.Sprintf("超收异常：应收 %d 分，已收 %d 分，本次登记 %d 分，将超收 %d 分",
				settlement.ReceivableFee, settlement.ReceivedFee, req.Amount, overAmount))
		return
	}

	now := time.Now()
	paymentRecord := PaymentRecord{
		ID:            newID("pay"),
		SettlementID:  settlement.ID,
		OrderID:       order.ID,
		Amount:        req.Amount,
		PaymentMethod: paymentMethod,
		PaymentDate:   paymentDate,
		PaymentIndex:  paymentIndex,
		CreatedAt:     now,
	}
	a.data.PaymentRecords = append(a.data.PaymentRecords, paymentRecord)

	settlement.ReceivedFee = newReceived
	settlement.UnreceivedFee = unreceived
	settlement.PaymentCount = paymentIndex

	order.ReceivedFee = newReceived
	order.UnreceivedFee = unreceived
	order.PaymentCount = paymentIndex
	order.PaymentMethod = paymentMethod

	if newReceived == settlement.ReceivableFee {
		settlement.Status = "paid"
		settlement.PaidAt = &now
		order.Status = StatusPaid
		order.PaidAt = &now
		a.appendAuditLocked(order.ID, "pay",
			fmt.Sprintf("第%d次到款：%s，金额 %d 分，已全额到账", paymentIndex, paymentMethod, req.Amount))
	} else {
		settlement.Status = "partial_paid"
		order.Status = StatusPartialPaid
		a.appendAuditLocked(order.ID, "pay",
			fmt.Sprintf("第%d次到款：%s，金额 %d 分，累计已收 %d 分，剩余 %d 分",
				paymentIndex, paymentMethod, req.Amount, newReceived, unreceived))
	}

	settlement.Payments = a.findPaymentsBySettlement(settlement.ID)
	sort.Slice(settlement.Payments, func(i, j int) bool {
		return settlement.Payments[i].PaymentIndex < settlement.Payments[j].PaymentIndex
	})

	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存收款记录失败")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"order":      order,
		"settlement": settlement,
		"payment":    paymentRecord,
	})
}

func (a *App) findPaymentsBySettlement(settlementID string) []PaymentRecord {
	var result []PaymentRecord
	for _, p := range a.data.PaymentRecords {
		if p.SettlementID == settlementID {
			result = append(result, p)
		}
	}
	return result
}

func (a *App) cancelOrder(w http.ResponseWriter, orderID string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := a.findOrderIndex(orderID)
	if idx < 0 {
		writeError(w, http.StatusNotFound, "订单不存在")
		return
	}
	order := &a.data.Orders[idx]
	if order.Status == StatusPaid {
		writeError(w, http.StatusConflict, "已收款订单不能取消")
		return
	}
	if order.Status == StatusCancelled {
		writeError(w, http.StatusConflict, "订单已取消")
		return
	}
	now := time.Now()
	order.Status = StatusCancelled
	order.CancelledAt = &now

	if order.SettlementID != "" {
		for i := range a.data.Settlements {
			if a.data.Settlements[i].ID == order.SettlementID {
				a.data.Settlements[i].Status = "cancelled"
				break
			}
		}
	}

	a.appendAuditLocked(order.ID, "cancel", "取消订单")

	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存取消状态失败")
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (a *App) handleSettlements(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.mu.Lock()
	settlements := append([]Settlement(nil), a.data.Settlements...)
	for i := range settlements {
		payments := a.findPaymentsBySettlement(settlements[i].ID)
		sort.Slice(payments, func(p, q int) bool {
			return payments[p].PaymentIndex < payments[q].PaymentIndex
		})
		settlements[i].Payments = payments
		if settlements[i].Status == "unpaid" && settlements[i].ReceivedFee == 0 {
			settlements[i].UnreceivedFee = settlements[i].ReceivableFee
		}
	}
	a.mu.Unlock()
	sort.Slice(settlements, func(i, j int) bool {
		return settlements[i].CreatedAt.After(settlements[j].CreatedAt)
	})
	writeJSON(w, http.StatusOK, settlements)
}

func (a *App) handleAuditLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.mu.Lock()
	logs := append([]AuditLog(nil), a.data.AuditLogs...)
	a.mu.Unlock()
	sort.Slice(logs, func(i, j int) bool {
		return logs[i].CreatedAt.After(logs[j].CreatedAt)
	})
	writeJSON(w, http.StatusOK, logs)
}

func buildOrder(req createOrderRequest) (Order, error) {
	req.CustomerName = strings.TrimSpace(req.CustomerName)
	req.Origin = strings.TrimSpace(req.Origin)
	req.Destination = strings.TrimSpace(req.Destination)
	req.VehicleType = strings.TrimSpace(req.VehicleType)
	if req.CustomerName == "" || req.Origin == "" || req.Destination == "" {
		return Order{}, errors.New("客户、起点和终点都不能为空")
	}
	if req.VehicleType == "" {
		req.VehicleType = "van"
	}
	if req.DistanceKM <= 0 {
		return Order{}, errors.New("配送公里数必须大于 0")
	}
	if req.WeightKG <= 0 {
		return Order{}, errors.New("货物重量必须大于 0")
	}
	order := Order{
		ID:           newID("ord"),
		OrderNo:      nextBizNo("ORD"),
		CustomerName: req.CustomerName,
		Origin:       req.Origin,
		Destination:  req.Destination,
		VehicleType:  req.VehicleType,
		DistanceKM:   req.DistanceKM,
		WeightKG:     req.WeightKG,
		Urgent:       req.Urgent,
		Remark:       strings.TrimSpace(req.Remark),
		Status:       StatusDraft,
		CreatedAt:    time.Now(),
	}
	applyPricing(&order)
	return order, nil
}

func applyPricing(order *Order) {
	baseFeeByVehicle := map[string]int{
		"bike":  1500,
		"van":   2800,
		"truck": 4600,
	}
	base, ok := baseFeeByVehicle[order.VehicleType]
	if !ok {
		base = baseFeeByVehicle["van"]
		order.VehicleType = "van"
	}
	order.BaseFee = base
	order.DistanceFee = int(math.Round(order.DistanceKM * 420))
	overWeight := math.Max(0, order.WeightKG-100)
	order.WeightFee = int(math.Round(overWeight * 8))
	if order.Urgent {
		order.UrgentFee = int(math.Round(float64(order.BaseFee+order.DistanceFee+order.WeightFee) * 0.18))
	}
	order.TotalFee = order.BaseFee + order.DistanceFee + order.WeightFee + order.UrgentFee
}

func (a *App) findOrderIndex(id string) int {
	for i := range a.data.Orders {
		if a.data.Orders[i].ID == id {
			return i
		}
	}
	return -1
}

func (a *App) appendAuditLocked(orderID, action, message string) {
	a.data.AuditLogs = append(a.data.AuditLogs, AuditLog{
		ID:        newID("log"),
		OrderID:   orderID,
		Action:    action,
		Message:   message,
		CreatedAt: time.Now(),
	})
}

func (a *App) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(a.dataFile), 0755); err != nil {
		return err
	}
	content, err := json.MarshalIndent(a.data, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(a.dataFile, content, 0644)
}

func nextBizNo(prefix string) string {
	return fmt.Sprintf("%s-%s-%04d", prefix, time.Now().Format("20060102-150405"), time.Now().Nanosecond()%10000)
}

func newID(prefix string) string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return prefix + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return prefix + "-" + hex.EncodeToString(b[:])
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
