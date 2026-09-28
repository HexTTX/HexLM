import { computed, watch } from 'vue';
import { useRoute, useRouter, type LocationQuery, type LocationQueryValue } from 'vue-router';

// A detail dialog kept in the list page's query. The first key names what is open and the rest hold
// the dialog's own view (a tab, a filter, a page). Opening pushes a history entry, so browser back
// closes the dialog, a refresh keeps it open and a copied link opens it; view changes replace the
// entry. The list's own query parameters are left as they are.
export function useQueryDialog(keys: readonly [string, ...string[]]) {
    const route = useRoute();
    const router = useRouter();
    const idKey = keys[0];

    const openId = computed(() => queryString(route.query[idKey]));

    let closing = false;
    watch(openId, () => {
        closing = false;
    });

    function param(key: string): string {
        return queryString(route.query[key]);
    }

    function listQuery(): LocationQuery {
        const query = { ...route.query };
        for (const key of keys) delete query[key];
        return query;
    }

    function open(id: string, view: Record<string, string> = {}) {
        void router.push({ query: withView({ ...listQuery(), [idKey]: id }, view) });
    }

    // An empty value drops its key, so the address only carries what differs from the default view.
    function update(view: Record<string, string>) {
        void router.replace({ query: withView({ ...route.query }, view) });
    }

    // Opened from this list, the entry before is the same list without the dialog, so closing steps
    // back and leaves nothing to reopen it with forward. Opened from a link or another page, closing
    // drops the dialog from the address in place, and back still leads where the user came from.
    function close() {
        if (!openId.value || closing) return;
        closing = true;
        const query = listQuery();
        const back = router.options.history.state.back;
        if (typeof back === 'string' && back === router.resolve({ path: route.path, query }).fullPath) {
            router.back();
        } else {
            void router.replace({ query });
        }
    }

    return { openId, param, open, update, close };
}

function queryString(value: LocationQueryValue | LocationQueryValue[] | undefined): string {
    return typeof value === 'string' ? value : '';
}

function withView(query: LocationQuery, view: Record<string, string>): LocationQuery {
    for (const [key, value] of Object.entries(view)) {
        if (value) query[key] = value;
        else delete query[key];
    }
    return query;
}
