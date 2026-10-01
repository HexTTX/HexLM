/******************************************************************************
 *  File: frontend/e2e/teleport-target-availability.spec.ts
 *  Description: Frontend module for teleport-target-availability spec, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-13
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { expect, test } from "@playwright/test";
import { mockAuthenticatedAdminSession } from "./helpers/auth";

async function expectNoPageHorizontalOverflow(
	page: import("@playwright/test").Page,
) {
	await expect
		.poll(() =>
			page.evaluate(() => ({
				clientWidth: document.documentElement.clientWidth,
				scrollWidth: document.documentElement.scrollWidth,
			})),
		)
		.toEqual({
			clientWidth: await page.evaluate(
				() => document.documentElement.clientWidth,
			),
			scrollWidth: await page.evaluate(
				() => document.documentElement.clientWidth,
			),
		});
}

test.beforeEach(async ({ page }) => {
	await mockAuthenticatedAdminSession(page);

	await page.route("**/api/install/status", (route) =>
		route.fulfill({ json: { installed: true } }),
	);
	await page.route("**/api/v1/apps", (route) =>
		route.fulfill({
			json: [
				{
					app_id: "teleport-e2e-app",
					name: "Teleport E2E App",
					status: "active",
				},
			],
		}),
	);
	await page.route("**/api/v1/apps/teleport-e2e-app", (route) =>
		route.fulfill({
			json: { cloud_enabled: true, login_mode: "card" },
		}),
	);
	await page.route("**/api/v1/cloud/vars*", (route) =>
		route.fulfill({
			json: { items: [], max_keys: 200, max_value_bytes: 16384, max_key_chars: 64, max_note_chars: 100 },
		}),
	);
	await page.route("**/api/v1/lines/teleport-e2e-app/editions", (route) =>
		route.fulfill({
			json: { base_feat_codes: [], editions: [] },
		}),
	);
	await page.route("**/api/v1/license/cards*", (route) =>
		route.fulfill({
			json: { items: [], total: 0 },
		}),
	);
	await page.route("**/api/v1/license/cards/allowance*", (route) =>
		route.fulfill({
			json: { live: 0, cards: 0, gifts: 0, cap: 200, remaining: 200, grant_kind: "time", redeem_ttl_days: 7 },
		}),
	);
	await page.route("**/api/v1/license/users*", (route) =>
		route.fulfill({
			json: { items: [], total: 0 },
		}),
	);
});

test("keeps lazy-loaded mobile actions available after Teleport targets render", async ({
	page,
}) => {
	const errors: string[] = [];
	page.on("console", (message) => {
		if (message.type() === "error") errors.push(message.text());
	});
	page.on("pageerror", (error) => errors.push(error.message));
	await page.setViewportSize({ width: 390, height: 844 });

	await page.goto("/cloud/config");
	await expect(page.getByTestId("cloud-config-page")).toBeVisible();
	await expect(page.getByTestId("cloud-var-mobile-create-button")).toBeVisible();
	await page.getByTestId("cloud-var-mobile-create-button").click();
	await expect(page.getByRole("dialog")).toBeVisible();
	await expectNoPageHorizontalOverflow(page);

	await page.goto("/license/cards");
	await expect(page.getByTestId("card-batch-page")).toBeVisible();
	await expect(page.getByTestId("card-batch-mobile-issue-button")).toBeVisible();
	await expectNoPageHorizontalOverflow(page);

	await page.goto("/license/users");
	await expect(page.getByTestId("end-user-page")).toBeVisible();
	await expect(page.getByTestId("end-user-mobile-create-button")).toBeVisible();
	await expectNoPageHorizontalOverflow(page);

	await page.reload();
	await expect(page.getByTestId("end-user-page")).toBeVisible();
	await expect(page.getByTestId("end-user-mobile-create-button")).toBeVisible();
	expect(errors).toEqual([]);
});

test("keeps lazy-loaded header actions available across wide desktop viewports", async ({
	page,
}) => {
	const errors: string[] = [];
	page.on("console", (message) => {
		if (message.type() === "error") errors.push(message.text());
	});
	page.on("pageerror", (error) => errors.push(error.message));
	for (const viewport of [
		{ width: 1440, height: 900 },
		{ width: 1280, height: 800 },
		{ width: 1366, height: 768 },
	]) {
		await page.setViewportSize(viewport);
		await page.goto("/license/cards");
		await expect(page.getByTestId("card-batch-page")).toBeVisible();
		await expect(
			page.getByRole("button", { name: "卡密管理说明" }),
		).toBeVisible();
		await expectNoPageHorizontalOverflow(page);
	}
	expect(errors).toEqual([]);
});
