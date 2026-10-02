// useStoreGuard: what the buyer pages do when the server's anti-abuse limits answer (decisions
// StoreRateInit and StoreHumanCheck). A question opens a small dialog and, once answered, the same
// request is sent again with the answer; a full limit counts down until the request may be retried.
import { computed, ref } from 'vue';
import { useSafeTimers } from '@/composables/useSafeTimers';
import { STORE_HUMAN_CHECK, STORE_HUMAN_PROOF_HEADER, storeRequestError, storeRetrySeconds } from '@/types/store';

/** The buyer closed the question without answering; the request is dropped. */
export class StoreHumanCheckClosed extends Error {
    constructor() {
        super('picture check closed');
        this.name = 'StoreHumanCheckClosed';
    }
}

/** Request headers carrying an answer, when there is one. */
export function humanProofHeaders(proof: string): Record<string, string> | undefined {
    return proof ? { [STORE_HUMAN_PROOF_HEADER]: proof } : undefined;
}

export interface StoreQuestion {
    id: string;
    image: string;
    // The last answer was wrong, so this is a new question.
    wrong: boolean;
}

export function useStoreGuard() {
    const { setSafeTimeout } = useSafeTimers();
    const question = ref<StoreQuestion | null>(null);
    const cooldown = ref(0);
    let reply: ((proof: string | null) => void) | null = null;

    function settle(proof: string | null) {
        const done = reply;
        reply = null;
        done?.(proof);
    }

    function ask(id: string, image: string, wrong: boolean): Promise<string | null> {
        question.value = { id, image: `data:image/png;base64,${image}`, wrong };
        return new Promise(resolve => { reply = resolve; });
    }

    /** Answers the open question; the request goes again with it. */
    function answer(text: string) {
        if (question.value && text.trim()) settle(`${question.value.id}:${text.trim()}`);
    }

    /** Asks for another picture: the request goes again without an answer. */
    function another() {
        settle('');
    }

    function close() {
        question.value = null;
        settle(null);
    }

    /**
     * Sends a request and answers the questions it is asked. send gets the answer to carry, empty
     * at first. A closed question throws StoreHumanCheckClosed; other failures go to the caller.
     */
    async function guarded<T>(send: (proof: string) => Promise<T>): Promise<T> {
        let proof = '';
        for (;;) {
            try {
                const result = await send(proof);
                question.value = null;
                return result;
            } catch (err: unknown) {
                const failure = storeRequestError(err);
                if (failure.code !== STORE_HUMAN_CHECK || !failure.humanId) {
                    question.value = null;
                    throw err;
                }
                const next = await ask(failure.humanId, failure.humanImage, proof !== '');
                if (next === null) throw new StoreHumanCheckClosed();
                proof = next;
            }
        }
    }

    /** Starts counting down to when a rate limited request may be tried again. */
    function coolDown(retryAfter: string) {
        const until = Date.now() + storeRetrySeconds(retryAfter) * 1000;
        const tick = () => {
            cooldown.value = Math.max(0, Math.ceil((until - Date.now()) / 1000));
            if (cooldown.value > 0) setSafeTimeout(tick, 1000);
        };
        tick();
    }

    const coolingDown = computed(() => cooldown.value > 0);

    return { question, cooldown, coolingDown, answer, another, close, guarded, coolDown };
}
