import { expect, test, type Page, type Route } from "@playwright/test";

const product = {
	id: "product-e2e",
	name: "多件购买商品",
	type: "time",
	price: 12.5,
	display_amount_minor: 1250,
	currency: "CNY",
	description: "用于游客结账验证的测试商品",
	stock: 50,
	sold: 0,
	max_quantity_per_order: 2,
	checkout_available: true,
};

type OrderHandler = (
	route: Route,
	payload: Record<string, unknown>,
	attempt: number,
) => Promise<void> | void;

async function mockStorefront(
	page: Page,
	onOrder: OrderHandler,
): Promise<void> {
	let orderAttempt = 0;
	await page.route("**/api/**", async (route) => {
		const request = route.request();
		const path = new URL(request.url()).pathname;
		if (path === "/api/install/status")
			return route.fulfill({ json: { installed: true } });
		if (path === "/api/shop/products")
			return route.fulfill({
				json: { checkout_available: true, products: [product] },
			});
		if (path === "/api/shop/channels")
			return route.fulfill({
				json: {
					channels: [{ id: "channel-e2e", name: "测试渠道", code: "alipay" }],
				},
			});
		if (path === "/api/shop/checkout-challenges") {
			return route.fulfill({
				json: {
					challenge_id: "challenge-e2e",
					image:
						'data:image/svg+xml,%3Csvg xmlns="http://www.w3.org/2000/svg" width="160" height="48"%3E%3C/svg%3E',
				},
			});
		}
		if (path === "/api/shop/checkout-challenges/verify") {
			expect(request.postDataJSON()).toEqual(
				expect.objectContaining({
					challenge_id: "challenge-e2e",
					answer: "ABCD",
					product_id: product.id,
					quantity: 2,
				}),
			);
			return route.fulfill({ json: { checkout_pass: "pass-e2e" } });
		}
		if (path === "/api/shop/orders") {
			orderAttempt++;
			return onOrder(
				route,
				request.postDataJSON() as Record<string, unknown>,
				orderAttempt,
			);
		}
		return route.fulfill({ json: {} });
	});
}

async function fillCheckout(page: Page, quantity: string): Promise<void> {
	await page.getByTestId("shop-product-buy").click();
	const dialog = page.getByTestId("shop-checkout-dialog");
	await expect(dialog).toBeVisible();
	await dialog.locator("#shop-checkout-quantity").fill(quantity);
	await dialog.locator("#shop-checkout-email").fill("buyer@example.test");
	await dialog.locator("#shop-checkout-password").fill("query-password");
	await dialog
		.locator("#shop-checkout-password-confirm")
		.fill("query-password");
}

function expectCheckoutPayload(payload: Record<string, unknown>): void {
	expect(payload).toEqual(
		expect.objectContaining({
			product_id: product.id,
			quantity: 2,
			display_amount_minor: 2500,
		}),
	);
}

function fulfillOrder(route: Route, orderNo: string): Promise<void> {
	return route.fulfill({
		json: {
			order_no: orderNo,
			total_amount: "25.00",
			status: "pending",
			order_token: "token-e2e",
		},
	});
}

test("allows a normal multi-quantity guest checkout without showing a challenge", async ({
	page,
}) => {
	await mockStorefront(page, (route, payload, attempt) => {
		expect(attempt).toBe(1);
		expectCheckoutPayload(payload);
		expect(payload.checkout_pass).toBeFalsy();
		return fulfillOrder(route, "ORDER-NORMAL");
	});
	await page.goto("/shop/e2e-key");
	await fillCheckout(page, "2");
	await page.getByRole("button", { name: "立即支付" }).click();
	await expect(page.getByTestId("shop-checkout-result")).toContainText(
		"ORDER-NORMAL",
	);
	await expect(page.getByTestId("shop-checkout-challenge")).toHaveCount(0);
});

test("enforces the per-order quantity maximum before creating an order", async ({
	page,
}) => {
	await mockStorefront(page, () => {
		throw new Error("an invalid client quantity must not reach the order API");
	});
	await page.goto("/shop/e2e-key");
	await fillCheckout(page, "3");
	const quantityInput = page.locator("#shop-checkout-quantity");
	await expect(quantityInput).toHaveAttribute("max", "2");
	await page.getByRole("button", { name: "立即支付" }).click();
	await expect(quantityInput).toBeFocused();
});

test("surfaces a recoverable rate-limit response without showing a challenge", async ({
	page,
}) => {
	await mockStorefront(page, (route, payload, attempt) => {
		expect(attempt).toBe(1);
		expectCheckoutPayload(payload);
		return route.fulfill({
			status: 429,
			headers: { "Retry-After": "30" },
			json: {
				code: "checkout_rate_limited",
				error: "下单请求过于频繁，请稍后重试",
			},
		});
	});
	await page.goto("/shop/e2e-key");
	await fillCheckout(page, "2");
	await page.getByRole("button", { name: "立即支付" }).click();
	await expect(page.getByTestId("shop-checkout-error")).toContainText(
		"下单请求过于频繁，请稍后重试",
	);
	await expect(page.getByTestId("shop-checkout-challenge")).toHaveCount(0);
});

test("obtains a scoped pass after a challenge and retries the original quantity once", async ({
	page,
}) => {
	await mockStorefront(page, (route, payload, attempt) => {
		expectCheckoutPayload(payload);
		if (attempt === 1)
			return route.fulfill({
				status: 403,
				json: { code: "checkout_challenge_required", message: "请完成验证" },
			});
		expect(attempt).toBe(2);
		expect(payload.checkout_pass).toBe("pass-e2e");
		return fulfillOrder(route, "ORDER-CHALLENGE");
	});
	await page.goto("/shop/e2e-key");
	await fillCheckout(page, "2");
	await page.getByRole("button", { name: "立即支付" }).click();
	const challenge = page.getByTestId("shop-checkout-challenge");
	await expect(challenge).toBeVisible();
	await expect(page.getByTestId("shop-checkout-error")).toContainText(
		"请完成图形验证后继续下单",
	);
	await challenge.locator("#shop-checkout-challenge-answer").fill("ABCD");
	await challenge.getByRole("button", { name: "验证并继续" }).click();
	await expect(page.getByTestId("shop-checkout-result")).toContainText(
		"ORDER-CHALLENGE",
	);
	await expect(challenge).toHaveCount(0);
});
