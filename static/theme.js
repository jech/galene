/* Light, dark, or whatever the browser prefers.  The user's choice is kept in
   localStorage as 'light' or 'dark'; no entry means "follow the browser".
   The resolved theme is written as data-theme on the root element, which is
   all the stylesheets look at. */

const THEME_KEY = 'galene-theme';
const THEME_ORDER = ['auto', 'light', 'dark'];
const darkQuery = matchMedia('(prefers-color-scheme: dark)');

/* Inline icons, so that pages without Font Awesome get the same button. */
function themeIcon(body) {
    return '<svg viewBox="0 0 24 24" width="17" height="17" fill="none" ' +
        'stroke="currentColor" stroke-width="1.8" stroke-linecap="round">' +
        body + '</svg>';
}

const THEME_ICONS = {
    auto: themeIcon('<circle cx="12" cy="12" r="9"/>' +
                    '<path d="M12 3a9 9 0 0 0 0 18z" fill="currentColor"/>'),
    light: themeIcon('<circle cx="12" cy="12" r="4"/>' +
                     '<path d="M12 2v2M12 20v2M2 12h2M20 12h2' +
                     'M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4' +
                     'M19.1 4.9l-1.4 1.4M6.3 17.7l-1.4 1.4"/>'),
    dark: themeIcon('<path d="M20 14.5A8.5 8.5 0 0 1 9.5 4a7 7 0 0 0 ' +
                    '10.5 10.5z"/>'),
};

/** @returns {'auto'|'light'|'dark'} */
function themeChoice() {
    let choice = localStorage.getItem(THEME_KEY);
    return THEME_ORDER.includes(choice) ? choice : 'auto';
}

/** Resolves the choice against the browser preference and paints the buttons. */
function applyTheme() {
    let choice = themeChoice();
    let theme = choice === 'auto' ? (darkQuery.matches ? 'dark' : 'light') :
        choice;

    let root = document.documentElement;
    root.dataset.theme = theme;
    root.dataset.themeChoice = choice;

    let next = THEME_ORDER[(THEME_ORDER.indexOf(choice) + 1) %
                           THEME_ORDER.length];
    let label = `Theme: ${choice}` + (choice === 'auto' ? ` (${theme})` : '') +
        `, click for ${next}`;
    for(let button of document.querySelectorAll('[data-theme-toggle]')) {
        button.innerHTML = THEME_ICONS[choice];
        button.title = label;
        button.setAttribute('aria-label', label);
    }
    for(let select of document.querySelectorAll('[data-theme-select]')) {
        if(select.value !== choice)
            select.value = choice;
    }
}

/** @param {'auto'|'light'|'dark'} choice */
function setThemeChoice(choice) {
    if(choice === 'auto')
        localStorage.removeItem(THEME_KEY);
    else
        localStorage.setItem(THEME_KEY, choice);
    applyTheme();
}

function cycleTheme() {
    let index = THEME_ORDER.indexOf(themeChoice());
    setThemeChoice(THEME_ORDER[(index + 1) % THEME_ORDER.length]);
}

/* Applied straight away, so that the page never paints in the wrong theme. */
applyTheme();

/* The buttons only exist once the document has been parsed. */
if(document.readyState === 'loading')
    document.addEventListener('DOMContentLoaded', applyTheme);
else
    applyTheme();

darkQuery.addEventListener('change', applyTheme);

document.addEventListener('click', function(e) {
    let button = e.target.closest('[data-theme-toggle]');
    if(!button)
        return;
    e.preventDefault();
    cycleTheme();
});

document.addEventListener('change', function(e) {
    if(e.target.matches('[data-theme-select]'))
        setThemeChoice(e.target.value);
});
