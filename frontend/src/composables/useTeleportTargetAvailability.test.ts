/******************************************************************************
 *  File: frontend/src/composables/useTeleportTargetAvailability.test.ts
 *  Description: Frontend module for useTeleportTargetAvailability test, with helpers and types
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

import { afterEach, describe, expect, it } from "vitest";
import { defineComponent, nextTick, onMounted } from "vue";
import { mount } from "@vue/test-utils";
import { useTeleportTargetAvailability } from "./useTeleportTargetAvailability";

const Harness = defineComponent({
	setup() {
		return useTeleportTargetAvailability();
	},
	template: "<span />",
});

const LateTargetHarness = defineComponent({
	components: { Harness },
	setup() {
		onMounted(() => {
			const headerTarget = document.createElement("div");
			headerTarget.id = "app-header-actions";
			headerTarget.dataset.teleportTargetTest = "true";
			const filterTarget = document.createElement("div");
			filterTarget.id = "app-filter-actions";
			filterTarget.dataset.teleportTargetTest = "true";
			document.body.append(headerTarget, filterTarget);
		});
	},
	template: "<Harness />",
});

afterEach(() => {
	document
		.querySelectorAll("[data-teleport-target-test]")
		.forEach((target) => target.remove());
});

describe("useTeleportTargetAvailability", () => {
	it("checks targets inserted by the parent layout after page setup", async () => {
		const wrapper = mount(LateTargetHarness);
		const child = wrapper.findComponent(Harness);
		expect(child.vm.hasAppHeaderActions).toBe(false);
		expect(child.vm.hasAppFilterActions).toBe(false);

		await nextTick();

		expect(child.vm.hasAppHeaderActions).toBe(true);
		expect(child.vm.hasAppFilterActions).toBe(true);
		wrapper.unmount();
	});

	it("provides an explicit refresh for target changes after mount", async () => {
		const wrapper = mount(Harness);
		const headerTarget = document.createElement("div");
		headerTarget.id = "app-header-actions";
		headerTarget.dataset.teleportTargetTest = "true";
		document.body.append(headerTarget);

		wrapper.vm.updateTeleportTargets();
		await nextTick();

		expect(wrapper.vm.hasAppHeaderActions).toBe(true);
		wrapper.unmount();
	});
});
