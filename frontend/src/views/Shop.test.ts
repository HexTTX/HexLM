import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { readFileSync } from "node:fs";
import { flushPromises, mount } from "@vue/test-utils";
import { nextTick, reactive } from "vue";
import Shop from "./Shop.vue";
import { publicApi } from "@/lib/axios";

const route = reactive<{
	params: Record<string, string>;
	query: Record<string, string>;
}>({
	params: { shopKey: "shop-key" },
	query: {},
});
const push = vi.fn();

vi.mock("vue-router", () => ({
	useRoute: () => route,
	useRouter: () => ({ push }),
}));

vi.mock("@/lib/axios", () => ({
	publicApi: {
		get: vi.fn(),
		post: vi.fn(),
	},
}));

const mockedPublicGet = vi.mocked(publicApi.get);
const mockedPublicPost = vi.mocked(publicApi.post);
const mountedWrappers: ReturnType<typeof mount>[] = [];

function mountShop() {
	const wrapper = mount(Shop, {
		global: {
			stubs: {
				Dialog: {
					props: ["open"],
					template: '<div v-if="open"><slot /></div>',
				},
				DialogContent: { template: "<div><slot /></div>" },
				DialogDescription: { template: "<div><slot /></div>" },
				DialogFooter: { template: "<div><slot /></div>" },
				DialogHeader: { template: "<div><slot /></div>" },
				DialogTitle: { template: "<div><slot /></div>" },
				Select: { template: "<div><slot /></div>" },
				SelectContent: { template: "<div><slot /></div>" },
				SelectItem: { template: "<div><slot /></div>" },
				SelectTrigger: { template: '<button type="button"><slot /></button>' },
				SelectValue: { template: "<span><slot /></span>" },
			},
		},
	});
	mountedWrappers.push(wrapper);
	return wrapper;
}

describe("Shop", () => {
	beforeEach(() => {
		localStorage.clear();
		vi.clearAllMocks();
		push.mockReset();
		route.params = { shopKey: "shop-key" };
		route.query = {};
		mockedPublicGet.mockResolvedValue({ data: { products: [] } });
		mockedPublicPost.mockResolvedValue({ data: {} });
	});

	afterEach(() => {
		mountedWrappers.splice(0).forEach((wrapper) => wrapper.unmount());
		vi.useRealTimers();
		vi.restoreAllMocks();
		sessionStorage.clear();
		localStorage.clear();
	});

	it("applies glassy default surface effects to the shop header without saved shop appearance settings", async () => {
		localStorage.setItem("vueuse-color-scheme", "dark");
		localStorage.setItem("hexlm-color-scheme:admin-shop", "light");
		const wrapper = mountShop();
		await flushPromises();
		const header = wrapper.get('[data-testid="shop-header"]');
		const headerElement = header.element as HTMLElement;

		expect(wrapper.get('[data-testid="shop-card-top"]').classes()).toEqual(
			expect.arrayContaining(["flex-[3]", "rounded-lg"]),
		);
		expect(wrapper.get('[data-testid="shop-card-top-body"]').classes()).toEqual(
			expect.arrayContaining(["items-center", "justify-center"]),
		);
		expect(
			wrapper.get('[data-testid="shop-announcement-empty"]').text(),
		).toContain("暂无公告");
		expect(wrapper.get('[data-testid="shop-card-bottom"]').classes()).toEqual(
			expect.arrayContaining(["flex-[7]", "rounded-lg"]),
		);
		expect(
			wrapper.get('[data-testid="shop-card-top-header"]').classes(),
		).toEqual(expect.arrayContaining(["h-10", "border-b"]));
		expect(
			wrapper.get('[data-testid="shop-card-top-header"]').text(),
		).toContain("公告");
		expect(
			wrapper.get('[data-testid="shop-card-bottom-header"]').classes(),
		).toEqual(expect.arrayContaining(["h-10", "border-b"]));
		expect(
			wrapper.get('[data-testid="shop-card-bottom-header"]').text(),
		).toContain("商品");
		expect(
			wrapper.get('[data-testid="shop-card-bottom-body"]').classes(),
		).toEqual(expect.arrayContaining(["items-center", "justify-center"]));
		expect(wrapper.get('[data-testid="shop-products-empty"]').text()).toContain(
			"暂无商品",
		);
		expect(wrapper.get('[data-testid="shop-page"]').classes()).toEqual(
			expect.arrayContaining(["h-dvh", "overflow-hidden"]),
		);
		expect(wrapper.get('[data-testid="shop-content"]').classes()).toEqual(
			expect.arrayContaining(["custom-scrollbar", "overflow-y-auto"]),
		);
		expect(wrapper.get('[data-testid="shop-header-frame"]').classes()).toEqual(
			expect.arrayContaining(["mx-auto", "max-w-[1320px]", "px-4"]),
		);
		expect(mockedPublicGet).toHaveBeenCalledWith("/api/shop/products", {
			params: { shop_key: "shop-key" },
			timeout: 15000,
		});
		expect(header.classes()).toEqual(
			expect.arrayContaining(["app-shell-panel", "backdrop-blur"]),
		);
		expect(wrapper.find('[data-testid="shop-theme-toggle"]').exists()).toBe(
			false,
		);
		expect(wrapper.find('button[aria-label="切换主题"]').exists()).toBe(false);
		expect(wrapper.find('[data-testid="shop-header-logo"]').exists()).toBe(
			true,
		);
		expect(
			wrapper.get('[data-testid="shop-header-brand-zone"]').classes(),
		).toContain("w-12");
		expect(
			wrapper.get('[data-testid="shop-header-brand-zone"]').classes(),
		).not.toContain("border-r");
		expect(wrapper.get('[data-testid="shop-header-module"]').classes()).toEqual(
			expect.arrayContaining(["flex", "min-w-0"]),
		);
		expect(
			wrapper.get('[data-testid="shop-header-content"]').classes(),
		).toContain("pr-0");
		expect(
			wrapper.find('[data-testid="shop-header-module-chevron"]').exists(),
		).toBe(false);
		expect(wrapper.get('[data-testid="shop-header-logo"]').classes()).toContain(
			"animate-heartbeat",
		);
		expect(wrapper.get('[data-testid="shop-header-logo"]').classes()).toEqual(
			expect.arrayContaining(["h-9", "w-9"]),
		);
		expect(
			readFileSync("src/components/shop/ShopHeader.vue", "utf8"),
		).toContain("animation: heartbeat 2s ease-in-out infinite");
		expect(wrapper.find('[data-testid="shop-header-separator"]').exists()).toBe(
			false,
		);
		expect(wrapper.find('[data-testid="shop-app-icon"]').exists()).toBe(false);
		expect(wrapper.text()).toContain("在线商城");
		expect(wrapper.findAll('button[aria-label^="切换到"]')).toHaveLength(1);
		const colorModeButton = wrapper.get('button[aria-label^="切换到"]');
		const initialLabel = colorModeButton.attributes("aria-label");
		expect(initialLabel).toMatch(/^切换到(暗色|亮色)模式$/);

		await colorModeButton.trigger("click");
		await nextTick();

		expect(
			wrapper.get('button[aria-label^="切换到"]').attributes("aria-label"),
		).not.toBe(initialLabel);
		expect(localStorage.getItem("vueuse-color-scheme")).toBe("dark");
		expect(localStorage.getItem("hexlm-color-scheme:admin-shop")).toBe("dark");
		expect(headerElement.style.getPropertyValue("--surface-opacity")).toBe(
			"0.9",
		);
		expect(
			headerElement.style.getPropertyValue("--surface-backdrop-filter"),
		).toBe("blur(24px)");
	});

	it("renders the shop title directly after the brand mark without mounting a theme controller", async () => {
		const wrapper = mountShop();
		await flushPromises();

		expect(wrapper.text()).toContain("在线商城");
		expect(wrapper.find("svg.lucide-shopping-bag").exists()).toBe(false);
		expect(wrapper.find('[data-testid="shop-theme-toggle"]').exists()).toBe(
			false,
		);
	});

	it("renders active products returned by the public shop endpoint", async () => {
		mockedPublicGet.mockResolvedValueOnce({
			data: {
				products: [
					{
						id: "product-month",
						name: "月卡套餐",
						description: "30 天授权",
						type: "time",
						price: 68,
						original_price: 88,
						time_value: 43200,
						points_value: 0,
						stock: 100,
						sold: 12,
					},
				],
			},
		});

		const wrapper = mountShop();
		await flushPromises();

		expect(wrapper.find('[data-testid="shop-products-grid"]').exists()).toBe(
			true,
		);
		expect(
			wrapper.get('[data-testid="shop-products-grid"]').classes(),
		).toContain("lg:grid-cols-4");
		expect(
			(
				wrapper.get('[data-testid="shop-products-grid"]').element as HTMLElement
			).style.getPropertyValue("--shop-product-grid-rows"),
		).toBe("2");
		expect(wrapper.get('[data-testid="shop-product-card"]').text()).toContain(
			"月卡套餐",
		);
		expect(wrapper.get('[data-testid="shop-product-card"]').text()).toContain(
			"30 天授权",
		);
		expect(wrapper.get('[data-testid="shop-product-price"]').text()).toContain(
			"¥68.00",
		);
		expect(
			wrapper
				.get('[data-testid="shop-product-visual"]')
				.attributes("data-product-visual-theme"),
		).toBe("month");
		expect(wrapper.find('[data-testid="shop-products-empty"]').exists()).toBe(
			false,
		);
	});

	it("filters products through the shared type tabs without changing checkout availability", async () => {
		mockedPublicGet.mockResolvedValueOnce({
			data: {
				checkout_available: true,
				products: [
					{
						id: "time-day",
						name: "天卡",
						type: "time",
						price: 8,
						time_value: 1440,
						checkout_available: true,
					},
					{
						id: "points-small",
						name: "微型点卡",
						type: "points",
						price: 12,
						points_value: 64,
						checkout_available: true,
					},
				],
			},
		});

		const wrapper = mountShop();
		await flushPromises();

		expect(
			wrapper
				.get('[data-testid="shop-product-type-tabs"]')
				.attributes("aria-label"),
		).toBe("商品类型");
		expect(wrapper.findAll('[data-testid="shop-product-card"]')).toHaveLength(
			2,
		);

		await wrapper
			.get('[data-testid="shop-product-type-points"]')
			.trigger("click");
		await nextTick();

		expect(wrapper.findAll('[data-testid="shop-product-card"]')).toHaveLength(
			1,
		);
		expect(wrapper.get('[data-testid="shop-product-card"]').text()).toContain(
			"微型点卡",
		);
		expect(
			wrapper.get('[data-testid="shop-product-buy"]').attributes("disabled"),
		).toBeUndefined();
	});

	it("renders permanent products without formatting their zero time value as exhausted", async () => {
		mockedPublicGet.mockResolvedValueOnce({
			data: {
				products: [
					{
						id: "product-permanent",
						name: "永久授权",
						type: "time",
						price: 168,
						time_value: 0,
						points_value: 0,
						is_permanent: true,
						stock: -1,
					},
				],
			},
		});

		const wrapper = mountShop();
		await flushPromises();

		expect(wrapper.get('[data-testid="shop-product-card"]').text()).toContain(
			"永久",
		);
	});

	it("keeps product browsing available but disables purchases when checkout is gated off", async () => {
		mockedPublicGet.mockResolvedValueOnce({
			data: {
				checkout_available: false,
				products: [
					{
						id: "product-gated",
						name: "月卡",
						type: "time",
						price: 68,
						time_value: 43200,
					},
				],
			},
		});

		const wrapper = mountShop();
		await flushPromises();

		expect(
			wrapper.get('[data-testid="shop-checkout-unavailable"]').text(),
		).toContain("商城购买功能暂未开放");
		expect(
			(
				wrapper.get('[data-testid="shop-product-buy"]')
					.element as HTMLButtonElement
			).disabled,
		).toBe(true);
		expect(wrapper.get('[data-testid="shop-product-buy"]').text()).toContain(
			"暂未开放",
		);
	});

	it("renders the QR payment image and removes the buy entry after a checkout gate response", async () => {
		mockedPublicGet.mockImplementation((url) => {
			if (url === "/api/shop/products")
				return Promise.resolve({
					data: {
						checkout_available: true,
						products: [
							{
								id: "product-qr",
								name: "月卡",
								type: "time",
								price: 68,
								time_value: 43200,
							},
						],
					},
				}) as ReturnType<typeof publicApi.get>;
			return Promise.resolve({
				data: { channels: [{ id: "channel-1", name: "扫码支付", code: "qr" }] },
			}) as ReturnType<typeof publicApi.get>;
		});
		mockedPublicPost.mockRejectedValueOnce({
			response: {
				status: 503,
				data: { code: "checkout_unavailable", error: "商城购买功能暂未开放" },
			},
		});

		const wrapper = mountShop();
		await flushPromises();
		await wrapper.get('[data-testid="shop-product-buy"]').trigger("click");
		await flushPromises();
		await wrapper.get("#shop-checkout-email").setValue("buyer@example.test");
		await wrapper.get("#shop-checkout-password").setValue("password-123");
		await wrapper
			.get("#shop-checkout-password-confirm")
			.setValue("password-123");
		await wrapper
			.get('[data-testid="shop-checkout-dialog"] form')
			.trigger("submit");
		await flushPromises();

		expect(wrapper.get('[data-testid="shop-checkout-error"]').text()).toContain(
			"商城购买功能暂未开放",
		);
		expect(
			(
				wrapper.get('[data-testid="shop-product-buy"]')
					.element as HTMLButtonElement
			).disabled,
		).toBe(true);
		expect(mockedPublicPost).toHaveBeenCalledWith(
			"/api/shop/orders",
			expect.objectContaining({
				product_id: "product-qr",
				payment_channel_id: "channel-1",
			}),
			expect.any(Object),
		);
	});

	it("submits the server quote when creating an order", async () => {
		mockedPublicGet.mockImplementation((url) => {
			if (url === "/api/shop/products")
				return Promise.resolve({
					data: {
						checkout_available: true,
						products: [
							{
								id: "product-quoted",
								name: "月卡",
								type: "time",
								price: 62.5,
								promotion_id: "promotion-1",
								display_amount_minor: 6250,
								currency: "CNY",
								quote_expires_at: "2026-08-09T04:00:00Z",
								checkout_available: true,
							},
						],
					},
				}) as ReturnType<typeof publicApi.get>;
			return Promise.resolve({
				data: { channels: [{ id: "channel-1", name: "扫码支付", code: "qr" }] },
			}) as ReturnType<typeof publicApi.get>;
		});
		mockedPublicPost.mockResolvedValueOnce({
			data: { order_no: "ORDER-QUOTED", order_token: "token-quoted" },
		});

		const wrapper = mountShop();
		await flushPromises();
		await wrapper.get('[data-testid="shop-product-buy"]').trigger("click");
		await flushPromises();
		await wrapper.get("#shop-checkout-email").setValue("buyer@example.test");
		await wrapper.get("#shop-checkout-password").setValue("password-123");
		await wrapper
			.get("#shop-checkout-password-confirm")
			.setValue("password-123");
		await wrapper
			.get('[data-testid="shop-checkout-dialog"] form')
			.trigger("submit");
		await flushPromises();

		expect(mockedPublicPost).toHaveBeenCalledWith(
			"/api/shop/orders",
			expect.objectContaining({
				product_id: "product-quoted",
				promotion_id: "promotion-1",
				display_amount_minor: 6250,
				payment_channel_id: "channel-1",
				quantity: 1,
			}),
			expect.any(Object),
		);
		expect(mockedPublicGet).toHaveBeenCalledWith("/api/shop/channels", {
			params: {
				shop_key: "shop-key",
				product_id: "product-quoted",
				quantity: 1,
			},
			timeout: 10000,
		});
	});

	it("counts query passwords by Unicode scalars at the 64-character boundary", async () => {
		mockedPublicGet.mockImplementation((url) => {
			if (url === "/api/shop/products")
				return Promise.resolve({
					data: {
						checkout_available: true,
						products: [
							{
								id: "product-unicode-password",
								name: "月卡",
								type: "time",
								price: 68,
								display_amount_minor: 6800,
								checkout_available: true,
							},
						],
					},
				}) as ReturnType<typeof publicApi.get>;
			return Promise.resolve({
				data: { channels: [{ id: "channel-1", name: "扫码支付", code: "qr" }] },
			}) as ReturnType<typeof publicApi.get>;
		});
		mockedPublicPost.mockResolvedValueOnce({
			data: { order_no: "ORDER-UNICODE" },
		});
		const password = `${"a".repeat(63)}😀`;

		const wrapper = mountShop();
		await flushPromises();
		await wrapper.get('[data-testid="shop-product-buy"]').trigger("click");
		await flushPromises();
		await wrapper.get("#shop-checkout-email").setValue("buyer@example.test");
		await wrapper.get("#shop-checkout-password").setValue(password);
		await wrapper.get("#shop-checkout-password-confirm").setValue(password);
		await wrapper
			.get('[data-testid="shop-checkout-dialog"] form')
			.trigger("submit");
		await flushPromises();

		expect(mockedPublicPost).toHaveBeenCalledWith(
			"/api/shop/orders",
			expect.objectContaining({
				query_password: password,
			}),
			expect.any(Object),
		);
		expect(wrapper.find('[data-testid="shop-checkout-error"]').exists()).toBe(
			false,
		);
	});

	it("removes stale payment links when polling advances the order beyond pending", async () => {
		vi.useFakeTimers();
		vi.setSystemTime(new Date("2026-08-09T00:00:00Z"));
		mockedPublicGet.mockImplementation((url) => {
			if (url === "/api/shop/products")
				return Promise.resolve({
					data: {
						checkout_available: true,
						products: [
							{
								id: "product-payment-link",
								name: "月卡",
								type: "time",
								price: 68,
								display_amount_minor: 6800,
								checkout_available: true,
							},
						],
					},
				}) as ReturnType<typeof publicApi.get>;
			if (url === "/api/shop/channels") {
				return Promise.resolve({
					data: {
						channels: [{ id: "channel-1", name: "扫码支付", code: "qr" }],
					},
				}) as ReturnType<typeof publicApi.get>;
			}
			return Promise.resolve({
				data: {
					order_no: "ORDER-PAYMENT-LINK",
					status: "paid",
					fulfillment_status: "pending",
					payment_init_status: "ready",
				},
			}) as ReturnType<typeof publicApi.get>;
		});
		mockedPublicPost.mockResolvedValueOnce({
			data: {
				order_no: "ORDER-PAYMENT-LINK",
				shop_key: "shop-key",
				order_token: "token-payment-link",
				status: "pending",
				payment_init_status: "ready",
				pay_url: "https://pay.example.test/order",
				expires_at: "2026-08-09T00:30:00Z",
			},
		});

		const wrapper = mountShop();
		await flushPromises();
		await wrapper.get('[data-testid="shop-product-buy"]').trigger("click");
		await flushPromises();
		await wrapper.get("#shop-checkout-email").setValue("buyer@example.test");
		await wrapper.get("#shop-checkout-password").setValue("password-123");
		await wrapper
			.get("#shop-checkout-password-confirm")
			.setValue("password-123");
		await wrapper
			.get('[data-testid="shop-checkout-dialog"] form')
			.trigger("submit");
		await flushPromises();
		expect(
			wrapper.get('[data-testid="shop-checkout-result"]').text(),
		).toContain("打开支付入口");

		await vi.advanceTimersByTimeAsync(2000);
		await flushPromises();

		expect(
			wrapper.get('[data-testid="shop-checkout-result"]').text(),
		).toContain("正在发货");
		expect(
			wrapper.get('[data-testid="shop-checkout-result"]').text(),
		).not.toContain("打开支付入口");
		expect(
			wrapper.get('[data-testid="shop-checkout-result"]').text(),
		).not.toContain("支付入口确认中");
	});

	it("polls event-keyed delivery notifications every ten seconds until terminal", async () => {
		vi.useFakeTimers();
		vi.setSystemTime(new Date("2026-08-09T00:00:00Z"));
		mockedPublicGet.mockImplementation((url) => {
			if (url === "/api/shop/products")
				return Promise.resolve({
					data: {
						checkout_available: true,
						products: [
							{
								id: "product-delivered",
								name: "月卡",
								type: "time",
								price: 68,
								display_amount_minor: 6800,
								checkout_available: true,
							},
						],
					},
				}) as ReturnType<typeof publicApi.get>;
			if (url === "/api/shop/channels") {
				return Promise.resolve({
					data: {
						channels: [{ id: "channel-1", name: "扫码支付", code: "qr" }],
					},
				}) as ReturnType<typeof publicApi.get>;
			}
			return Promise.resolve({
				data: {
					order_no: "ORDER-DELIVERED",
					status: "delivered",
					fulfillment_status: "delivered",
					card_code: "SHOP-CARD-DELIVERED",
					notifications: { "order.delivered": "sent" },
				},
			}) as ReturnType<typeof publicApi.get>;
		});
		mockedPublicPost.mockResolvedValueOnce({
			data: {
				order_no: "ORDER-DELIVERED",
				shop_key: "shop-key",
				order_token: "token-delivered",
				status: "delivered",
				fulfillment_status: "delivered",
				card_code: "SHOP-CARD-DELIVERED",
				notifications: { "order.delivered": "pending" },
			},
		});

		const wrapper = mountShop();
		await flushPromises();
		await wrapper.get('[data-testid="shop-product-buy"]').trigger("click");
		await flushPromises();
		await wrapper.get("#shop-checkout-email").setValue("buyer@example.test");
		await wrapper.get("#shop-checkout-password").setValue("password-123");
		await wrapper
			.get("#shop-checkout-password-confirm")
			.setValue("password-123");
		await wrapper
			.get('[data-testid="shop-checkout-dialog"] form')
			.trigger("submit");
		await flushPromises();

		const orderPollCount = () =>
			mockedPublicGet.mock.calls.filter(([url]) =>
				String(url).includes("/api/shop/orders/"),
			).length;
		await vi.advanceTimersByTimeAsync(9999);
		expect(orderPollCount()).toBe(0);
		await vi.advanceTimersByTimeAsync(1);
		await flushPromises();
		expect(orderPollCount()).toBe(1);
		await vi.advanceTimersByTimeAsync(20000);
		expect(orderPollCount()).toBe(1);
	});

	it("stops checkout polling when paid fulfillment needs manual review", async () => {
		vi.useFakeTimers();
		mockedPublicGet.mockImplementation((url) => {
			if (url === "/api/shop/products")
				return Promise.resolve({
					data: {
						checkout_available: true,
						products: [
							{
								id: "product-review",
								name: "月卡",
								type: "time",
								price: 68,
								checkout_available: true,
							},
						],
					},
				}) as ReturnType<typeof publicApi.get>;
			return Promise.resolve({
				data: { channels: [{ id: "channel-1", name: "扫码支付", code: "qr" }] },
			}) as ReturnType<typeof publicApi.get>;
		});
		mockedPublicPost.mockResolvedValueOnce({
			data: {
				order_no: "ORDER-REVIEW",
				shop_key: "shop-key",
				order_token: "token-review",
				status: "paid",
				fulfillment_status: "manual_review",
			},
		});

		const wrapper = mountShop();
		await flushPromises();
		await wrapper.get('[data-testid="shop-product-buy"]').trigger("click");
		await flushPromises();
		await wrapper.get("#shop-checkout-email").setValue("buyer@example.test");
		await wrapper.get("#shop-checkout-password").setValue("password-123");
		await wrapper
			.get("#shop-checkout-password-confirm")
			.setValue("password-123");
		await wrapper
			.get('[data-testid="shop-checkout-dialog"] form')
			.trigger("submit");
		await flushPromises();

		expect(
			wrapper.get('[data-testid="shop-checkout-result"]').text(),
		).toContain("支付成功，发货待处理");
		await vi.advanceTimersByTimeAsync(60000);
		await flushPromises();
		expect(
			mockedPublicGet.mock.calls.filter(([url]) =>
				String(url).includes("/api/shop/orders/"),
			),
		).toHaveLength(0);
	});

	it("refreshes an active checkout immediately when the page becomes visible", async () => {
		vi.useFakeTimers();
		vi.setSystemTime(new Date("2026-08-09T00:00:00Z"));
		const visibilityState = vi
			.spyOn(document, "visibilityState", "get")
			.mockReturnValue("visible");
		mockedPublicGet.mockImplementation((url) => {
			if (url === "/api/shop/products")
				return Promise.resolve({
					data: {
						checkout_available: true,
						products: [
							{
								id: "product-visible",
								name: "月卡",
								type: "time",
								price: 68,
								display_amount_minor: 6800,
								checkout_available: true,
							},
						],
					},
				}) as ReturnType<typeof publicApi.get>;
			if (url === "/api/shop/channels") {
				return Promise.resolve({
					data: {
						channels: [{ id: "channel-1", name: "扫码支付", code: "qr" }],
					},
				}) as ReturnType<typeof publicApi.get>;
			}
			return Promise.resolve({
				data: {
					order_no: "ORDER-VISIBLE",
					status: "pending",
					payment_init_status: "ready",
					expires_at: "2026-08-09T00:30:00Z",
					pay_url: "https://pay.example.test/visible",
				},
			}) as ReturnType<typeof publicApi.get>;
		});
		mockedPublicPost.mockResolvedValueOnce({
			data: {
				order_no: "ORDER-VISIBLE",
				shop_key: "shop-key",
				order_token: "token-visible",
				status: "pending",
				payment_init_status: "ready",
				expires_at: "2026-08-09T00:30:00Z",
			},
		});

		const wrapper = mountShop();
		await flushPromises();
		await wrapper.get('[data-testid="shop-product-buy"]').trigger("click");
		await flushPromises();
		await wrapper.get("#shop-checkout-email").setValue("buyer@example.test");
		await wrapper.get("#shop-checkout-password").setValue("password-123");
		await wrapper
			.get("#shop-checkout-password-confirm")
			.setValue("password-123");
		await wrapper
			.get('[data-testid="shop-checkout-dialog"] form')
			.trigger("submit");
		await flushPromises();

		document.dispatchEvent(new Event("visibilitychange"));
		await flushPromises();

		expect(
			mockedPublicGet.mock.calls.filter(([url]) =>
				String(url).includes("/api/shop/orders/"),
			),
		).toHaveLength(1);
		visibilityState.mockRestore();
	});

	it("refreshes the selected quote after the server reports a price change", async () => {
		let productRequestCount = 0;
		mockedPublicGet.mockImplementation((url) => {
			if (url === "/api/shop/products") {
				productRequestCount += 1;
				return Promise.resolve({
					data: {
						checkout_available: true,
						products: [
							{
								id: "product-price-change",
								name: "月卡",
								type: "time",
								price: productRequestCount === 1 ? 68 : 72,
								promotion_id:
									productRequestCount === 1 ? "promotion-old" : "promotion-new",
								display_amount_minor: productRequestCount === 1 ? 6800 : 7200,
								checkout_available: true,
							},
						],
					},
				}) as ReturnType<typeof publicApi.get>;
			}
			return Promise.resolve({
				data: { channels: [{ id: "channel-1", name: "扫码支付", code: "qr" }] },
			}) as ReturnType<typeof publicApi.get>;
		});
		mockedPublicPost.mockRejectedValueOnce({
			response: {
				status: 409,
				data: {
					code: "price_changed",
					error: "商品价格已变化",
					promotion_id: "promotion-new",
					display_amount_minor: 7200,
					currency: "CNY",
					quote_expires_at: "2026-08-09T04:05:00Z",
					checkout_available: true,
				},
			},
		});

		const wrapper = mountShop();
		await flushPromises();
		await wrapper.get('[data-testid="shop-product-buy"]').trigger("click");
		await flushPromises();
		await wrapper.get("#shop-checkout-email").setValue("buyer@example.test");
		await wrapper.get("#shop-checkout-password").setValue("password-123");
		await wrapper
			.get("#shop-checkout-password-confirm")
			.setValue("password-123");
		await wrapper
			.get('[data-testid="shop-checkout-dialog"] form')
			.trigger("submit");
		await flushPromises();

		expect(productRequestCount).toBe(2);
		expect(wrapper.get('[data-testid="shop-checkout-error"]').text()).toContain(
			"已刷新最新报价",
		);
		expect(
			wrapper.get('[data-testid="shop-checkout-dialog"]').text(),
		).toContain("¥72.00");
	});

	it("drops stale channels and checkout selection when switching shops", async () => {
		let resolveFirstChannels: ((value: unknown) => void) | undefined;
		const firstChannels = new Promise((resolve) => {
			resolveFirstChannels = resolve;
		});
		mockedPublicGet.mockImplementation((url, config) => {
			const key = (config?.params as { shop_key?: string } | undefined)
				?.shop_key;
			if (url === "/api/shop/products") {
				return Promise.resolve({
					data: {
						checkout_available: true,
						products: [{ id: `product-${key}`, name: key || "商品", price: 1 }],
					},
				}) as ReturnType<typeof publicApi.get>;
			}
			if (key === "shop-key")
				return firstChannels as ReturnType<typeof publicApi.get>;
			return Promise.resolve({
				data: {
					channels: [{ id: "channel-b", name: "商城 B 渠道", code: "b" }],
				},
			}) as ReturnType<typeof publicApi.get>;
		});

		const wrapper = mountShop();
		await flushPromises();
		await wrapper.get('[data-testid="shop-product-buy"]').trigger("click");
		await nextTick();
		route.params = { shopKey: "shop-b" };
		await nextTick();
		await flushPromises();
		await wrapper.get('[data-testid="shop-product-buy"]').trigger("click");
		await nextTick();
		const channelTrigger = wrapper.get("#shop-checkout-channel-trigger");
		await channelTrigger.trigger("click");
		await nextTick();
		resolveFirstChannels?.({
			data: { channels: [{ id: "channel-a", name: "商城 A 渠道", code: "a" }] },
		});
		await flushPromises();

		expect(wrapper.text()).not.toContain("商城 A 渠道");
		expect(wrapper.text()).toContain("商城 B 渠道");
	});

	it("renders unbind products with their own visual theme and quota benefit", async () => {
		mockedPublicGet.mockResolvedValueOnce({
			data: {
				products: [
					{
						id: "product-unbind",
						name: "三次换绑卡",
						type: "unbind",
						card_usage_type: "unbind",
						unbind_quota: 3,
						price: 18,
						time_value: 0,
						points_value: 0,
					},
				],
			},
		});

		const wrapper = mountShop();
		await flushPromises();

		expect(
			wrapper
				.get('[data-testid="shop-product-visual"]')
				.attributes("data-product-visual-theme"),
		).toBe("unbind");
		expect(wrapper.get('[data-testid="shop-product-card"]').text()).toContain(
			"3次换绑",
		);
	});

	it("maps standard time and point benefits to stable visual themes", async () => {
		mockedPublicGet.mockResolvedValueOnce({
			data: {
				products: [
					{
						id: "time-day",
						name: "天卡",
						type: "time",
						price: 1,
						time_value: 1440,
					},
					{
						id: "time-week",
						name: "周卡",
						type: "time",
						price: 1,
						time_value: 10080,
					},
					{
						id: "time-month",
						name: "月卡",
						type: "time",
						price: 1,
						time_value: 43200,
					},
					{
						id: "time-quarter",
						name: "季卡",
						type: "time",
						price: 1,
						time_value: 129600,
					},
					{
						id: "time-year",
						name: "年卡",
						type: "time",
						price: 1,
						time_value: 525600,
					},
					{
						id: "time-permanent",
						name: "永久",
						type: "time",
						price: 1,
						time_value: 0,
						is_permanent: true,
					},
					{
						id: "time-custom",
						name: "自定义时长",
						type: "time",
						price: 1,
						time_value: 720,
					},
					{
						id: "points-micro",
						name: "微型",
						type: "points",
						price: 1,
						points_value: 64,
					},
					{
						id: "points-standard",
						name: "标准",
						type: "points",
						price: 1,
						points_value: 128,
					},
					{
						id: "points-performance",
						name: "性能",
						type: "points",
						price: 1,
						points_value: 256,
					},
					{
						id: "points-professional",
						name: "专业",
						type: "points",
						price: 1,
						points_value: 512,
					},
					{
						id: "points-peak",
						name: "巅峰",
						type: "points",
						price: 1,
						points_value: 1024,
					},
					{
						id: "points-supreme",
						name: "无上",
						type: "points",
						price: 1,
						points_value: 0,
						is_unlimited_points: true,
					},
					{
						id: "points-custom",
						name: "自定义点数",
						type: "points",
						price: 1,
						points_value: 300,
					},
				],
			},
		});

		const wrapper = mountShop();
		await flushPromises();

		const visuals = wrapper.findAll('[data-testid="shop-product-visual"]');
		expect(
			visuals.map((visual) => visual.attributes("data-product-visual-theme")),
		).toEqual([
			"day",
			"week",
			"month",
			"quarter",
			"year",
			"permanent",
			"custom-time",
			"micro",
			"standard",
			"performance",
			"professional",
			"peak",
			"supreme",
			"custom-points",
		]);
		expect(
			(visuals[2]!.element as HTMLElement).style.getPropertyValue(
				"--shop-product-visual-background",
			),
		).toContain("#E54863");
		expect(
			(visuals[12]!.element as HTMLElement).style.getPropertyValue(
				"--shop-product-visual-foreground",
			),
		).toBe("#E9C46A");
	});

	it("caps the desktop product grid at three rows before its internal scrollbar is needed", async () => {
		mockedPublicGet.mockResolvedValueOnce({
			data: {
				products: Array.from({ length: 13 }, (_, index) => ({
					id: `product-${index}`,
					name: `商品 ${index + 1}`,
					price: index + 1,
				})),
			},
		});

		const wrapper = mountShop();
		await flushPromises();

		const grid = wrapper.get('[data-testid="shop-products-grid"]');
		expect(
			(grid.element as HTMLElement).style.getPropertyValue(
				"--shop-product-grid-rows",
			),
		).toBe("3");
		expect(grid.classes()).toEqual(
			expect.arrayContaining(["custom-scrollbar", "overflow-y-auto"]),
		);
	});

	it("applies saved shop appearance settings without mounting a theme controller", () => {
		localStorage.setItem(
			"hexlm-appearance:admin-shop",
			JSON.stringify({
				panelOpacity: 0.65,
				blurIntensity: 2,
			}),
		);

		const wrapper = mountShop();
		const headerElement = wrapper.get('[data-testid="shop-header"]')
			.element as HTMLElement;

		expect(headerElement.style.getPropertyValue("--surface-opacity")).toBe(
			"0.65",
		);
		expect(
			headerElement.style.getPropertyValue("--surface-backdrop-filter"),
		).toBe("blur(2px)");
		expect(wrapper.find('button[aria-label="切换主题"]').exists()).toBe(false);
		expect(wrapper.findAll('button[aria-label^="切换到"]')).toHaveLength(1);
	});
});
