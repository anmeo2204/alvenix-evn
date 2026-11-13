import js from '@eslint/js'
import globals from 'globals'
import reactHooks from 'eslint-plugin-react-hooks'
import reactRefresh from 'eslint-plugin-react-refresh'
import tseslint from 'typescript-eslint'

/**
 * Flat ESLint config for the Vite + React 19 + TypeScript app. Prettier owns formatting (run
 * `npm run format`); ESLint only enforces correctness/hooks rules here, so the two never fight.
 */
export default tseslint.config(
    {ignores: ['dist', 'node_modules', 'public', 'tools', 'starter-template']},
    {
        extends: [js.configs.recommended, ...tseslint.configs.recommended],
        files: ['**/*.{ts,tsx}'],
        languageOptions: {
            ecmaVersion: 2022,
            globals: globals.browser,
        },
        plugins: {
            'react-hooks': reactHooks,
            'react-refresh': reactRefresh,
        },
        rules: {
            // Classic, universally-accepted hooks rules. The newer react-hooks v6 rules
            // (set-state-in-effect / purity / static-components) are React-Compiler-adjacent and
            // flag many valid existing patterns, so we don't enable them here.
            'react-hooks/rules-of-hooks': 'error',
            'react-hooks/exhaustive-deps': 'warn',
            'react-refresh/only-export-components': ['warn', {allowConstantExport: true}],
            // `any` is used sparingly and intentionally in a few ambient / 3rd-party spots.
            '@typescript-eslint/no-explicit-any': 'off',
            // The codebase uses the `cond && sideEffect()` / ternary statement idiom.
            '@typescript-eslint/no-unused-expressions': [
                'error',
                {allowShortCircuit: true, allowTernary: true},
            ],
        },
    },
)
