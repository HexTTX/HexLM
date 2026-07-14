import { ref } from 'vue';
import { defineStore } from 'pinia';

export interface DocsToolsHistorySnapshot {
    id: number;
    actualPath?: string;
    actualBody?: string;
    headers?: Record<string, string>;
    transport?: 'api' | 'toolApi';
    status: 'success' | 'error';
    statusCode: number;
    time: number;
    responseBody?: string;
    responseDecryptNotice?: string;
    requestPayloadEncoding?: 'plaintext' | 'ciphertext';
    responsePayloadEncoding?: 'plaintext' | 'ciphertext';
    timestamp: string;
}

export interface DocsToolsHistory {
    id: number;
    method: string;
    name?: string;
    path: string;
    body?: string;
    actualPath?: string;
    actualBody?: string;
    headers?: Record<string, string>;
    transport?: 'api' | 'toolApi';
    count?: number;
    status: 'success' | 'error';
    statusCode: number;
    time: number;
    responseBody?: string;
    responseDecryptNotice?: string;
    requestPayloadEncoding?: 'plaintext' | 'ciphertext';
    responsePayloadEncoding?: 'plaintext' | 'ciphertext';
    timestamp: string;
    snapshots?: DocsToolsHistorySnapshot[];
}

export const useDocsToolsHistoryStore = defineStore('docs-tools-history', () => {
    const history = ref<DocsToolsHistory[]>([]);
    const ownerKey = ref<string | null>(null);

    function restore(owner: string, loadPersistedHistory: () => DocsToolsHistory[]) {
        if (ownerKey.value === owner) {
            return;
        }

        history.value = loadPersistedHistory();
        ownerKey.value = owner;
    }

    return { history, restore };
});
