const api = {
  overview: "/api/overview",
  orders: "/api/orders",
  settlements: "/api/settlements",
  auditLogs: "/api/audit-logs",
};

const stateText = {
  draft: "待结算",
  settled: "待收款",
  partial_paid: "部分到款",
  paid: "已收款",
  cancelled: "已取消",
};

const paymentMethodText = {
  bank: "银行转账",
  alipay: "支付宝",
  wechat: "微信支付",
  cash: "现金",
  check: "支票",
  other: "其他",
};

let currentPaymentOrder = null;

const vehicleText = {
  bike: "电动车",
  van: "面包车",
  truck: "厢货",
};

const money = (cent) => `¥${(cent / 100).toFixed(2)}`;

function fmtTime(value) {
  if (!value) return "-";
  return new Date(value).toLocaleString("zh-CN", { hour12: false });
}

function fmtDate(value) {
  if (!value) return "-";
  return new Date(value).toLocaleDateString("zh-CN");
}

function todayStr() {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

async function request(url, options = {}) {
  const res = await fetch(url, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await res.json();
  if (!res.ok) {
    throw new Error(data.error || "请求失败");
  }
  return data;
}

async function loadAll() {
  const [overview, orders, settlements, logs] = await Promise.all([
    request(api.overview),
    request(api.orders),
    request(api.settlements),
    request(api.auditLogs),
  ]);
  renderStats(overview);
  renderOrders(orders);
  renderSettlements(settlements);
  renderAuditLogs(logs);
}

function renderStats(data) {
  const items = [
    ["订单总数", data.totalOrders],
    ["待结应收", money(data.receivableFee)],
    ["已收金额", money(data.paidFee + (data.partialReceivedFee || 0))],
    ["待收订单", (data.settledOrders || 0) + (data.partialPaidOrders || 0)],
  ];
  document.querySelector("#stats").innerHTML = items
    .map(([label, value]) => `<div class="stat"><span>${label}</span><strong>${value}</strong></div>`)
    .join("");
}

function renderOrders(orders) {
  document.querySelector("#orderCount").textContent = `${orders.length} 单`;
  document.querySelector("#orderRows").innerHTML = orders
    .map((order) => {
      const canSettle = order.status === "draft";
      const canPay = order.status === "settled" || order.status === "partial_paid";
      const canCancel = order.status === "draft" || order.status === "settled" || order.status === "partial_paid";
      const payButtonText = order.status === "partial_paid" ? "补录到款" : "确认收款";
      let feeExtra = `<div class="route">基础 ${money(order.baseFee)} / 里程 ${money(order.distanceFee)} / 重量 ${money(order.weightFee)}</div>`;
      if (order.status === "partial_paid") {
        feeExtra = `
          <div class="route">已收 ${money(order.receivedFee)} / 未收 ${money(order.unreceivedFee)}</div>
          <div class="route">共 ${order.paymentCount} 笔到款</div>
        `;
      }
      return `
        <tr>
          <td>
            <strong>${order.orderNo}</strong>
            <div class="route">${fmtTime(order.createdAt)}</div>
          </td>
          <td>
            ${escapeHtml(order.customerName)}
            <div class="route">${vehicleText[order.vehicleType] || order.vehicleType}${order.urgent ? " / 加急" : ""}</div>
          </td>
          <td>
            ${escapeHtml(order.origin)}
            <div class="route">到 ${escapeHtml(order.destination)}，${order.distanceKm} km，${order.weightKg} kg</div>
          </td>
          <td>
            <div class="fee">${money(order.totalFee)}</div>
            ${feeExtra}
          </td>
          <td><span class="tag ${order.status}">${stateText[order.status]}</span></td>
          <td>
            <div class="actions">
              ${canSettle ? `<button onclick="settleOrder('${order.id}')">生成结算单</button>` : ""}
              ${canPay ? `<button class="secondary" onclick="openPaymentModal('${order.id}')">${payButtonText}</button>` : ""}
              ${canCancel ? `<button class="warn" onclick="cancelOrder('${order.id}')">取消</button>` : ""}
            </div>
          </td>
        </tr>
      `;
    })
    .join("");
}

function renderSettlements(items) {
  document.querySelector("#settlementList").innerHTML =
    items.length === 0
      ? `<p class="message">暂无结算单</p>`
      : items
          .map((item) => {
            let statusText = "待收款";
            if (item.status === "paid") statusText = "已收款";
            else if (item.status === "partial_paid") statusText = "部分到款";
            else if (item.status === "cancelled") statusText = "已取消";

            const receivedFee = item.receivedFee || 0;
            const unreceivedFee = item.unreceivedFee != null ? item.unreceivedFee : item.receivableFee - receivedFee;

            let paymentsHtml = "";
            if (item.payments && item.payments.length > 0) {
              paymentsHtml = `
                <div class="payment-records">
                  <h4>到款记录</h4>
                  ${item.payments
                    .map(
                      (p) => `
                    <div class="payment-record">
                      <div>
                        <span class="badge">第${p.paymentIndex}次</span>
                        <span class="amount">${money(p.amount)}</span>
                        <div class="meta">${paymentMethodText[p.paymentMethod] || p.paymentMethod} · ${fmtDate(p.paymentDate)}</div>
                      </div>
                      <div class="meta">${fmtTime(p.createdAt)}</div>
                    </div>
                  `,
                    )
                    .join("")}
                </div>
              `;
            }

            return `
            <div class="item">
              <div class="item-head">
                <span>${item.settlementNo}</span>
                <span>${money(item.receivableFee)}</span>
              </div>
              <p>${escapeHtml(item.customerName)} / ${item.orderNo}</p>
              <p>${statusText}，${fmtTime(item.createdAt)}</p>
              ${item.status !== "cancelled" ? `
              <div class="summary-row">
                <span class="label">已收合计</span>
                <span class="value">${money(receivedFee)}</span>
              </div>
              <div class="summary-row unpaid">
                <span class="label">未收差额</span>
                <span class="value">${money(unreceivedFee)}</span>
              </div>
              ` : ""}
              ${paymentsHtml}
            </div>
          `;
          })
          .join("");
}

function renderAuditLogs(items) {
  document.querySelector("#auditList").innerHTML =
    items.length === 0
      ? `<p class="message">暂无记录</p>`
      : items
          .slice(0, 20)
          .map(
            (item) => `
            <div class="item">
              <div class="item-head">
                <span>${escapeHtml(item.action)}</span>
                <span>${fmtTime(item.createdAt)}</span>
              </div>
              <p>${escapeHtml(item.message)}</p>
            </div>
          `,
          )
          .join("");
}

async function settleOrder(id) {
  await runAction(() =>
    request(`/api/orders/${id}/settle`, {
      method: "POST",
      body: JSON.stringify({ remark: "前端确认生成结算单" }),
    }),
  );
}

async function openPaymentModal(orderId) {
  const orders = await request(api.orders);
  const order = orders.find((o) => o.id === orderId);
  if (!order) {
    alert("订单不存在");
    return;
  }
  currentPaymentOrder = order;

  const settlements = await request(api.settlements);
  const settlement = settlements.find((s) => s.id === order.settlementId);

  const receivedFee = order.receivedFee || 0;
  const unreceivedFee = order.unreceivedFee != null ? order.unreceivedFee : order.totalFee - receivedFee;

  let recordsHtml = "";
  if (settlement && settlement.payments && settlement.payments.length > 0) {
    recordsHtml = `
      <div class="payment-records">
        <h4>历史到款</h4>
        ${settlement.payments
          .map(
            (p) => `
          <div class="payment-record">
            <div>
              <span class="badge">第${p.paymentIndex}次</span>
              <span class="amount">${money(p.amount)}</span>
              <div class="meta">${paymentMethodText[p.paymentMethod] || p.paymentMethod} · ${fmtDate(p.paymentDate)}</div>
            </div>
          </div>
        `,
          )
          .join("")}
      </div>
    `;
  }

  document.querySelector("#paymentOrderInfo").innerHTML = `
    <div class="row"><span class="label">订单号</span><span class="value">${order.orderNo}</span></div>
    <div class="row"><span class="label">客户</span><span class="value">${escapeHtml(order.customerName)}</span></div>
    <div class="row"><span class="label">应收金额</span><span class="value">${money(order.totalFee)}</span></div>
    <div class="row"><span class="label">已收金额</span><span class="value">${money(receivedFee)}</span></div>
    <div class="row unpaid"><span class="label">未收差额</span><span class="value">${money(unreceivedFee)}</span></div>
    ${recordsHtml}
  `;

  document.querySelector("#paymentAmount").value = "";
  document.querySelector("#paymentAmount").placeholder = `最多可录入 ${(unreceivedFee / 100).toFixed(2)} 元`;
  document.querySelector("#paymentMethod").value = "";
  document.querySelector("#paymentDate").value = todayStr();
  document.querySelector("#paymentMsg").textContent = "";

  document.querySelector("#paymentModal").classList.remove("hidden");
}

function closePaymentModal() {
  currentPaymentOrder = null;
  document.querySelector("#paymentModal").classList.add("hidden");
}

async function submitPayment() {
  if (!currentPaymentOrder) return;

  const amountInput = document.querySelector("#paymentAmount");
  const methodSelect = document.querySelector("#paymentMethod");
  const dateInput = document.querySelector("#paymentDate");
  const msgEl = document.querySelector("#paymentMsg");

  const amountYuan = parseFloat(amountInput.value);
  if (!amountYuan || amountYuan <= 0) {
    msgEl.textContent = "请输入有效的到款金额";
    return;
  }
  const amountCent = Math.round(amountYuan * 100);

  const paymentMethod = methodSelect.value;
  if (!paymentMethod) {
    msgEl.textContent = "请选择收款方式";
    return;
  }

  const paymentDate = dateInput.value;
  if (!paymentDate) {
    msgEl.textContent = "请选择到账日期";
    return;
  }

  const unreceived = currentPaymentOrder.unreceivedFee != null ? currentPaymentOrder.unreceivedFee : currentPaymentOrder.totalFee - (currentPaymentOrder.receivedFee || 0);
  if (amountCent > unreceived) {
    msgEl.textContent = `到款金额不能超过未收差额 ${money(unreceived)}`;
    return;
  }

  try {
    await request(`/api/orders/${currentPaymentOrder.id}/record-payment`, {
      method: "POST",
      body: JSON.stringify({
        amount: amountCent,
        paymentMethod,
        paymentDate,
      }),
    });
    closePaymentModal();
    await loadAll();
  } catch (err) {
    msgEl.textContent = err.message;
  }
}

async function cancelOrder(id) {
  if (!window.confirm("确认取消该订单？")) return;
  await runAction(() => request(`/api/orders/${id}/cancel`, { method: "POST" }));
}

async function runAction(action) {
  try {
    await action();
    await loadAll();
  } catch (err) {
    alert(err.message);
  }
}

function escapeHtml(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

document.querySelector("#refreshBtn").addEventListener("click", loadAll);

document.querySelector("#orderForm").addEventListener("submit", async (event) => {
  event.preventDefault();
  const form = event.currentTarget;
  const formData = new FormData(form);
  const payload = {
    customerName: formData.get("customerName"),
    origin: formData.get("origin"),
    destination: formData.get("destination"),
    vehicleType: formData.get("vehicleType"),
    distanceKm: Number(formData.get("distanceKm")),
    weightKg: Number(formData.get("weightKg")),
    urgent: formData.get("urgent") === "on",
    remark: formData.get("remark"),
  };
  const msg = document.querySelector("#formMsg");
  try {
    await request(api.orders, { method: "POST", body: JSON.stringify(payload) });
    form.reset();
    form.vehicleType.value = "van";
    form.distanceKm.value = "12";
    form.weightKg.value = "180";
    msg.textContent = "订单已创建，费用已计算。";
    await loadAll();
  } catch (err) {
    msg.textContent = err.message;
  }
});

loadAll().catch((err) => {
  document.querySelector("#formMsg").textContent = err.message;
});
