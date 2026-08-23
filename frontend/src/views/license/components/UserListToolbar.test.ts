/******************************************************************************
 *  File: frontend/src/views/license/components/UserListToolbar.test.ts
 *  Description: Frontend module for UserListToolbar test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import { nextTick } from "vue";
import UserListToolbar from "./UserListToolbar.vue";
import { Select, SelectContent } from "@/components/ui/select";

type UserListToolbarProps = {
	searchQuery: string;
	statusFilter: "all" | "active" | "expired" | "banned" | "frozen" | "hidden";
	isManageMode: boolean;
	currentAppId: string | null;
	userCount: number;
	total: number;
	selectedCount: number;
	isAllSelected: boolean;
	isProcessing: boolean;
	isRefreshing: boolean;
};

function mountToolbar(overrides: Partial<UserListToolbarProps> = {}) {
	return mount(UserListToolbar, {
		attachTo: document.body,
		props: {
			searchQuery: "",
			statusFilter: "all",
			isManageMode: false,
			currentAppId: "app-1",
			userCount: 2,
			total: 10,
			selectedCount: 0,
			isAllSelected: false,
			isProcessing: false,
			isRefreshing: false,
			...overrides,
		},
	});
}

function headerButtonByText(text: string) {
	const button = Array.from(
		document.querySelectorAll<HTMLButtonElement>("#page-header-actions button"),
	).find((item) => item.textContent?.includes(text));
	if (!button) throw new Error(`Header button not found: ${text}`);
	return button;
}

function appHeaderButtonByText(text: string) {
	const button = Array.from(
		document.querySelectorAll<HTMLButtonElement>("#app-header-actions button"),
	).find((item) => item.textContent?.includes(text));
	if (!button) throw new Error(`App header button not found: ${text}`);
	return button;
}

function appFilterActionButton(testId: string) {
	const button = document.querySelector<HTMLButtonElement>(
		`#app-filter-actions [data-testid="${testId}"]`,
	);
	if (!button) throw new Error(`App filter action not found: ${testId}`);
	return button;
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
	const button = wrapper
		.findAll("button")
		.find((item) => item.text().includes(text));
	if (!button) throw new Error(`Button not found: ${text}`);
	return button;
}

function manageActionRail() {
	const rail = document.querySelector<HTMLElement>(
		'[data-testid="user-manage-action-rail"]',
	);
	if (!rail) throw new Error("Manage action rail not found");
	return rail;
}

function manageActionRailTransition() {
	const transition = document.querySelector<HTMLElement>(
		'[data-testid="user-manage-action-rail-transition"]',
	);
	if (!transition) throw new Error("Manage action rail transition not found");
	return transition;
}

function manageActionButtonByText(text: string) {
	const button = Array.from(
		manageActionRail().querySelectorAll<HTMLButtonElement>("button"),
	).find((item) => item.textContent?.trim() === text);
	if (!button) throw new Error(`Manage action button not found: ${text}`);
	return button;
}

function expectManagementButtonStyle(
	button: { classes: () => string[] } | HTMLButtonElement,
) {
	const classes =
		"classes" in button ? button.classes() : Array.from(button.classList);
	expect(classes).toEqual(
		expect.arrayContaining([
			"w-full",
			"sm:w-20",
			"border-primary/30",
			"app-control-panel",
			"text-primary",
			"hover:bg-primary/10",
		]),
	);
}

describe("UserListToolbar", () => {
	beforeEach(() => {
		document.body.innerHTML =
			'<div id="app-header-actions"></div><div id="app-filter-actions"></div><div id="page-header-actions"></div><div id="page-footer-actions"></div>';
	});

	afterEach(() => {
		document.body.innerHTML = "";
	});

	it("associates the user search input with a programmatic label", () => {
		const wrapper = mountToolbar();

		expect(
			wrapper.get('[data-testid="user-list-toolbar"]').classes(),
		).not.toContain("app-control-panel");
		expect(wrapper.get('label[for="user-search"]').text()).toContain(
			"搜索用户",
		);
		expect(wrapper.get("#user-search").attributes("aria-label")).toBe(
			"搜索用户",
		);
	});

	it("applies theme-controlled surfaces to search and management controls", () => {
		const wrapper = mountToolbar();

		expect(wrapper.get("#user-search").classes()).toContain(
			"app-control-panel",
		);
		// Search icon must paint above the frosted input, not under backdrop-filter.
		const searchIcon = wrapper.get(
			'[data-testid="user-search-filter-row"] svg',
		);
		expect(searchIcon.classes()).toEqual(
			expect.arrayContaining(["pointer-events-none", "z-10"]),
		);
		const statusFilter = wrapper.get(
			'[data-testid="user-status-filter-select"]',
		);
		const mobileManageButton = wrapper.get(
			'[data-testid="user-mobile-manage-button"]',
		);
		const desktopManageButton = wrapper.get(
			'[data-testid="user-desktop-manage-button"]',
		);
		expect(statusFilter.classes()).toContain("app-control-panel");
		expect(mobileManageButton.classes()).toContain("app-control-panel");
		expect(desktopManageButton.classes()).toContain("app-control-panel");
		expect(statusFilter.classes()).not.toContain("bg-muted/30");
		expect(mobileManageButton.classes()).not.toContain("bg-primary/5");
		expect(desktopManageButton.classes()).not.toContain("bg-primary/5");
	});

	it("emits search filter and header actions in normal mode", async () => {
		const wrapper = mountToolbar();
		await nextTick();

		await wrapper.get("#user-search").setValue("alpha");
		wrapper.getComponent(Select).vm.$emit("update:modelValue", "banned");
		await nextTick();
		const desktopExportButton = headerButtonByText("导出");
		expect(desktopExportButton.classList.contains("hidden")).toBe(true);
		expect(desktopExportButton.classList.contains("sm:inline-flex")).toBe(true);
		desktopExportButton.click();
		const refreshButton = headerButtonByText("刷新");
		expect(refreshButton.classList.contains("hidden")).toBe(true);
		expect(refreshButton.classList.contains("sm:inline-flex")).toBe(true);
		refreshButton.click();
		const mobileExportButton = appFilterActionButton(
			"user-mobile-export-button",
		);
		expect(mobileExportButton.classList.contains("sm:hidden")).toBe(true);
		expect(mobileExportButton.classList.contains("!flex-none")).toBe(true);
		mobileExportButton.click();
		const desktopManageButton = wrapper.get(
			'[data-testid="user-desktop-manage-button"]',
		);
		expectManagementButtonStyle(desktopManageButton);
		expect(desktopManageButton.classes()).toEqual(
			expect.arrayContaining(["hidden", "sm:inline-flex"]),
		);
		const mobileManageButton = wrapper.get(
			'[data-testid="user-mobile-manage-button"]',
		);
		expect(mobileManageButton.classes()).toEqual(
			expect.arrayContaining(["h-9", "w-9", "sm:hidden"]),
		);
		const searchFilterRow = wrapper.get(
			'[data-testid="user-search-filter-row"]',
		);
		expect(searchFilterRow.classes()).toEqual(
			expect.arrayContaining(["flex", "items-center", "gap-2"]),
		);
		expect(
			wrapper.get('[data-testid="user-status-filter-select"]').classes(),
		).toEqual(expect.arrayContaining(["w-24", "shrink-0", "sm:hidden"]));
		expect(wrapper.get('label[for="user-status-filter"]').text()).toBe(
			"筛选用户状态",
		);
		expect(
			wrapper
				.get('[data-testid="user-status-filter-select"]')
				.attributes("aria-labelledby"),
		).toBe("user-status-filter-label");
		const mobileStatusContent = wrapper.getComponent(SelectContent);
		expect(mobileStatusContent.props("class")).toContain("min-w-0");
		expect(mobileStatusContent.props("class")).toContain("sm:min-w-32");
		expect(
			wrapper.get('[data-testid="user-status-segmented-filters"]').classes(),
		).toContain("hexlm-filter-tabs-list");
		expect(
			wrapper
				.get('[data-testid="user-status-filter-chip-banned"]')
				.attributes("role"),
		).toBe("tab");
		expect(wrapper.find('[data-testid="list-search-filters"]').exists()).toBe(
			false,
		);
		await mobileManageButton.trigger("click");
		appHeaderButtonByText("授权体系说明").click();

		expect(
			document.querySelector("#page-footer-actions")?.textContent,
		).toContain("全部");
		expect(
			document.querySelector("#page-footer-actions")?.textContent,
		).toContain("10");
		expect(wrapper.emitted("update:searchQuery")?.[0]).toEqual(["alpha"]);
		expect(wrapper.emitted("update:statusFilter")?.[0]).toEqual(["banned"]);
		expect(wrapper.emitted("export-users")).toHaveLength(2);
		expect(wrapper.emitted("refresh-users")).toHaveLength(1);
		expect(wrapper.emitted("enter-manage-mode")).toHaveLength(1);
		expect(wrapper.emitted("show-help")).toHaveLength(1);
	});

	it("disables app-scoped actions when no app is selected", async () => {
		mountToolbar({ currentAppId: null, userCount: 0 });
		await nextTick();

		expect(headerButtonByText("导出").disabled).toBe(true);
		expect(headerButtonByText("刷新").disabled).toBe(true);
		expect(
			document.querySelector(
				'#app-filter-actions [data-testid="user-mobile-export-button"]',
			),
		).toBeNull();
		expect(
			(document.querySelector("#user-search") as HTMLInputElement).disabled,
		).toBe(true);
	});

	it("emits manage actions from the right-side vertical rail with selected users", async () => {
		const wrapper = mountToolbar({
			isManageMode: true,
			selectedCount: 2,
			statusFilter: "all",
		});
		await nextTick();

		const rail = manageActionRail();
		const transition = manageActionRailTransition();
		expect(transition.classList.contains("manage-rail-transition-host")).toBe(
			true,
		);
		expect(transition.classList.contains("manage-rail-slide")).toBe(true);
		expect(transition.classList.contains("z-page-action")).toBe(true);
		expect(
			wrapper.find('[data-testid="user-manage-action-rail"]').exists(),
		).toBe(false);
		for (const cardClass of [
			"rounded-lg",
			"border",
			"bg-background/95",
			"p-2",
			"shadow-lg",
			"backdrop-blur",
		]) {
			expect(rail.classList.contains(cardClass)).toBe(false);
		}
		const railButtons = Array.from(rail.querySelectorAll("button")).map(
			(button) => button.textContent?.trim(),
		);
		expect(railButtons).toEqual([
			"全选",
			"新建",
			"增加",
			"扣除",
			"正常",
			"过期",
			"冻结",
			"封禁",
			"隐藏",
			"删除",
		]);
		expect(
			rail.querySelectorAll(".manage-action-button-shell--peek"),
		).toHaveLength(10);
		expect(rail.querySelectorAll(".manage-action-button-label")).toHaveLength(
			10,
		);
		expect(
			rail.querySelectorAll('[data-testid="user-manage-action-separator"]'),
		).toHaveLength(3);
		expect(rail.classList.contains("overflow-x-hidden")).toBe(true);

		manageActionButtonByText("全选").click();
		manageActionButtonByText("新建").click();
		manageActionButtonByText("增加").click();
		manageActionButtonByText("扣除").click();
		manageActionButtonByText("正常").click();
		manageActionButtonByText("过期").click();
		manageActionButtonByText("冻结").click();
		manageActionButtonByText("封禁").click();
		manageActionButtonByText("隐藏").click();
		manageActionButtonByText("删除").click();
		const footerText =
			document.querySelector("#page-footer-actions")?.textContent || "";
		expect(footerText).not.toContain("退出");
		expect(footerText).not.toContain("新建");
		expect(footerText).not.toContain("隐藏");
		const exitButton = buttonByText(wrapper, "退出");
		expectManagementButtonStyle(exitButton);
		await exitButton.trigger("click");

		expect(
			document.querySelector("#page-footer-actions")?.textContent,
		).toContain("已选 2 人");
		expect(wrapper.emitted("open-create-dialog")).toHaveLength(1);
		expect(wrapper.emitted("toggle-select-all")).toHaveLength(1);
		expect(wrapper.emitted("open-deduct-dialog")).toHaveLength(1);
		expect(wrapper.emitted("open-add-dialog")).toHaveLength(1);
		expect(wrapper.emitted("exit-manage-mode")).toHaveLength(1);
		expect(wrapper.emitted("show-confirm")).toEqual([
			["active"],
			["expired"],
			["frozen"],
			["banned"],
			["hide"],
			["delete"],
		]);
	});
});
