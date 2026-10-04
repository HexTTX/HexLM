import type { Component } from 'vue';
import { Armchair, Clock, Coins, Megaphone, Puzzle, Smartphone, Snowflake } from 'lucide-vue-next';

// The icon of each item type, shared by the price list and the business board's revenue break.
export const PRICE_TYPE_ICONS: Record<string, Component> = {
    TIME: Clock,
    COIN: Coins,
    ReBind: Smartphone,
    Freeze: Snowflake,
    FeatCode: Puzzle,
    BizAd: Megaphone,
    SeatPack: Armchair,
};
