/******************************************************************************
 *  File: frontend/src/composables/useTeleportTargetAvailability.ts
 *  Description: Frontend module for useTeleportTargetAvailability, exporting useTeleportTargetAvailability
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

import { nextTick, onMounted, readonly, ref } from "vue";

const targetSelectors = {
	appHeaderActions: "#app-header-actions",
	appHeaderTabs: "#app-header-tabs",
	appFilterActions: "#app-filter-actions",
	pageHeaderActions: "#page-header-actions",
} as const;

export function useTeleportTargetAvailability() {
	const hasAppHeaderActions = ref(false);
	const hasAppHeaderTabs = ref(false);
	const hasAppFilterActions = ref(false);
	const hasPageHeaderActions = ref(false);
	function update() {
		if (typeof document === "undefined") return;

		hasAppHeaderActions.value =
			document.querySelector(targetSelectors.appHeaderActions) !== null;
		hasAppHeaderTabs.value =
			document.querySelector(targetSelectors.appHeaderTabs) !== null;
		hasAppFilterActions.value =
			document.querySelector(targetSelectors.appFilterActions) !== null;
		hasPageHeaderActions.value =
			document.querySelector(targetSelectors.pageHeaderActions) !== null;
	}

	// Existing layout targets are available during setup; reflect them in the first render.
	// The deferred post-mount update still covers lazy pages that mount before their layout targets.
	update();

	onMounted(() => {
		void nextTick(update);
	});

	return {
		hasAppHeaderActions: readonly(hasAppHeaderActions),
		hasAppHeaderTabs: readonly(hasAppHeaderTabs),
		hasAppFilterActions: readonly(hasAppFilterActions),
		hasPageHeaderActions: readonly(hasPageHeaderActions),
		updateTeleportTargets: update,
	};
}
