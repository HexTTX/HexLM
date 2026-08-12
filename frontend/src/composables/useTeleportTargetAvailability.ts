import { nextTick, onMounted, readonly, ref } from "vue";

const targetSelectors = {
	appHeaderActions: "#app-header-actions",
	appFilterActions: "#app-filter-actions",
	pageHeaderActions: "#page-header-actions",
} as const;

export function useTeleportTargetAvailability() {
	const hasAppHeaderActions = ref(false);
	const hasAppFilterActions = ref(false);
	const hasPageHeaderActions = ref(false);
	function update() {
		if (typeof document === "undefined") return;

		hasAppHeaderActions.value =
			document.querySelector(targetSelectors.appHeaderActions) !== null;
		hasAppFilterActions.value =
			document.querySelector(targetSelectors.appFilterActions) !== null;
		hasPageHeaderActions.value =
			document.querySelector(targetSelectors.pageHeaderActions) !== null;
	}

	onMounted(() => {
		void nextTick(update);
	});

	return {
		hasAppHeaderActions: readonly(hasAppHeaderActions),
		hasAppFilterActions: readonly(hasAppFilterActions),
		hasPageHeaderActions: readonly(hasPageHeaderActions),
		updateTeleportTargets: update,
	};
}
