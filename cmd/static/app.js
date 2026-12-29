import { initMap, requestUserLocation } from './map.js';
import { applySearch, fetchData, initCategoryScroll } from './restaurants.js';
import { initRoulette } from './roulette.js';
import { initSettings, initTheme } from './settings.js';
import { initBottomSheet } from './sheet.js';

initTheme();
initMap();
initSettings();
initBottomSheet();
initCategoryScroll();
initRoulette();
fetchData();

document.getElementById('search-form')?.addEventListener('submit', event => {
    event.preventDefault();
    applySearch();
});
document.getElementById('btn-gps')?.addEventListener('click', () => {
    requestUserLocation(() => applySearch(false));
});
