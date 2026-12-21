// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const test = require('node:test');

const {
    CONFIG_FILE_NAMES,
    MIGRATION_MARKER,
    adoptLegacyConfigFile,
    findConfigFileName,
    migrateLegacyUserDataDir,
    seedDesktopConfig
} = require('./userDataLayout.js');

function createTempRoot() {
    return fs.mkdtempSync(path.join(os.tmpdir(), 'honey-ledger-layout-'));
}

function createInstall(root, directoryName, configFileName) {
    const userDataDir = path.join(root, directoryName);

    fs.mkdirSync(path.join(userDataDir, 'conf'), { recursive: true });
    fs.mkdirSync(path.join(userDataDir, 'data'), { recursive: true });
    fs.writeFileSync(path.join(userDataDir, 'conf', configFileName), '[global]\nmode = production\n');
    fs.writeFileSync(path.join(userDataDir, 'data', 'ledger.db'), 'sqlite');

    return userDataDir;
}

test('migrates a Ratel Ledger data directory to the current name', () => {
    const root = createTempRoot();
    const legacyDir = createInstall(root, 'Ratel Ledger', 'ratel-ledger.ini');
    const currentDir = path.join(root, 'Honey Ledger');

    assert.equal(migrateLegacyUserDataDir(currentDir), 'Ratel Ledger');
    assert.equal(fs.existsSync(legacyDir), false, 'legacy directory should be gone');
    assert.equal(fs.existsSync(path.join(currentDir, 'conf', 'ratel-ledger.ini')), true);
    assert.equal(fs.existsSync(path.join(currentDir, 'data', 'ledger.db')), true, 'database must survive the move');
});

test('migrates the oldest HB Moxie data directory', () => {
    const root = createTempRoot();
    createInstall(root, 'HB Moxie', 'hbmoxie.ini');
    const currentDir = path.join(root, 'Honey Ledger');

    assert.equal(migrateLegacyUserDataDir(currentDir), 'HB Moxie');
    assert.equal(fs.existsSync(path.join(currentDir, 'conf', 'hbmoxie.ini')), true);
});

test('prefers the newest legacy directory and leaves the older one alone', () => {
    const root = createTempRoot();
    const ratelDir = createInstall(root, 'Ratel Ledger', 'ratel-ledger.ini');
    const oldestDir = createInstall(root, 'HB Moxie', 'hbmoxie.ini');
    const currentDir = path.join(root, 'Honey Ledger');

    assert.equal(migrateLegacyUserDataDir(currentDir), 'Ratel Ledger');
    assert.equal(fs.existsSync(path.join(currentDir, 'conf', 'ratel-ledger.ini')), true);
    assert.equal(fs.existsSync(ratelDir), false);
    assert.equal(fs.existsSync(oldestDir), true, 'the older directory is only used when the newer one is missing');
});

test('does not touch anything when a current config already exists', () => {
    const root = createTempRoot();
    const currentDir = createInstall(root, 'Honey Ledger', 'honey-ledger.ini');
    const legacyDir = createInstall(root, 'Ratel Ledger', 'ratel-ledger.ini');

    assert.equal(migrateLegacyUserDataDir(currentDir), null);
    assert.equal(fs.existsSync(path.join(currentDir, 'conf', 'honey-ledger.ini')), true);
    assert.equal(fs.existsSync(legacyDir), true);
});

test('merges into an existing directory that has no config yet', () => {
    const root = createTempRoot();
    const legacyDir = createInstall(root, 'Ratel Ledger', 'ratel-ledger.ini');
    const currentDir = path.join(root, 'Honey Ledger');

    // Electron creates cache directories before the app is ready.
    fs.mkdirSync(path.join(currentDir, 'Cache'), { recursive: true });
    fs.writeFileSync(path.join(currentDir, 'Cache', 'cache.bin'), 'cache');
    fs.mkdirSync(path.join(legacyDir, 'Cache'));
    fs.writeFileSync(path.join(legacyDir, 'Cache', 'cache.bin'), 'old cache');

    assert.equal(migrateLegacyUserDataDir(currentDir), 'Ratel Ledger');
    assert.equal(fs.existsSync(path.join(currentDir, 'conf', 'ratel-ledger.ini')), true);
    assert.equal(fs.readFileSync(path.join(currentDir, 'Cache', 'cache.bin'), 'utf8'), 'cache');
    assert.equal(fs.readFileSync(path.join(legacyDir, 'data', 'ledger.db'), 'utf8'), 'sqlite', 'original ledger must remain available');
    assert.equal(fs.readFileSync(path.join(currentDir, 'data', 'ledger.db'), 'utf8'), 'sqlite');
    assert.equal(fs.existsSync(path.join(currentDir, MIGRATION_MARKER)), false);
    assert.equal(migrateLegacyUserDataDir(currentDir), null, 'completed migration is not repeated');
});

test('collision preserves both databases and blocks any partial install', () => {
    const root = createTempRoot();
    const legacyDir = createInstall(root, 'Ratel Ledger', 'ratel-ledger.ini');
    const currentDir = path.join(root, 'Honey Ledger');
    fs.mkdirSync(path.join(currentDir, 'data'), { recursive: true });
    fs.writeFileSync(path.join(currentDir, 'data', 'ledger.db'), 'existing ledger');

    assert.throws(() => migrateLegacyUserDataDir(currentDir), /original data is preserved/);
    assert.equal(fs.readFileSync(path.join(legacyDir, 'data', 'ledger.db'), 'utf8'), 'sqlite');
    assert.equal(fs.readFileSync(path.join(currentDir, 'data', 'ledger.db'), 'utf8'), 'existing ledger');
    assert.equal(fs.existsSync(path.join(currentDir, MIGRATION_MARKER)), true);
    assert.throws(() => migrateLegacyUserDataDir(currentDir), /interrupted legacy-data migration/);
});

test('incomplete migration marker takes precedence over an installed config', () => {
    const root = createTempRoot();
    const currentDir = createInstall(root, 'Honey Ledger', 'honey-ledger.ini');
    fs.writeFileSync(path.join(currentDir, MIGRATION_MARKER), '{}');
    assert.throws(() => migrateLegacyUserDataDir(currentDir), /interrupted legacy-data migration/);
});

test('renames a legacy config file to the current name', () => {
    const root = createTempRoot();
    const legacyDir = createInstall(root, 'Ratel Ledger', 'ratel-ledger.ini');

    const configPath = adoptLegacyConfigFile(legacyDir);

    assert.equal(configPath, path.join(legacyDir, 'conf', CONFIG_FILE_NAMES[0]));
    assert.equal(fs.existsSync(configPath), true);
    assert.equal(fs.existsSync(path.join(legacyDir, 'conf', 'ratel-ledger.ini')), false);
});

test('keeps an existing current config file', () => {
    const root = createTempRoot();
    const currentDir = createInstall(root, 'Honey Ledger', 'honey-ledger.ini');
    createInstall(root, 'Ratel Ledger', 'ratel-ledger.ini');

    const configPath = adoptLegacyConfigFile(currentDir);

    assert.equal(configPath, path.join(currentDir, 'conf', 'honey-ledger.ini'));
    assert.equal(findConfigFileName(path.join(currentDir, 'conf')), 'honey-ledger.ini');
});

test('fresh desktop seed restricts registration only in user section and preserves source', () => {
    const root = createTempRoot();
    const source = path.join(root, 'server.ini');
    const dest = path.join(root, 'profile', 'conf', 'honey-ledger.ini');
    const original = '[other]\r\nenable_register = true\r\n[user]\r\nenable_register  = true\r\n[backup]\r\nenable_backup = true\r\n';
    fs.writeFileSync(source, original);
    assert.equal(seedDesktopConfig(source, dest), true);
    assert.equal(fs.readFileSync(dest, 'utf8'), original.replace('enable_register  = true', 'enable_register  = false'));
    assert.equal(fs.readFileSync(source, 'utf8'), original);
    fs.writeFileSync(dest, original);
    assert.equal(seedDesktopConfig(source, dest), false);
    assert.equal(fs.readFileSync(dest, 'utf8'), original);
});

test('desktop seed processes the actual shipped server template', () => {
    const root = createTempRoot();
    const source = path.resolve(__dirname, '../conf/honey-ledger.ini');
    const dest = path.join(root, 'desktop.ini');
    const original = fs.readFileSync(source, 'utf8');
    assert.equal(seedDesktopConfig(source, dest), true);
    const configured = fs.readFileSync(dest, 'utf8');
    assert.equal(configured, original.replace(/^(enable_register[ \t]*=[ \t]*)true$/m, '$1false'));
    assert.notEqual(configured, original);
});

test('desktop seed fails closed on missing or duplicate user registration setting', () => {
    const root = createTempRoot();
    const source = path.join(root, 'server.ini');
    const dest = path.join(root, 'desktop.ini');
    for (const content of ['[user]\nother = true\n', '[user]\nenable_register=true\nenable_register=false\n']) {
        fs.writeFileSync(source, content);
        assert.throws(() => seedDesktopConfig(source, dest), /exactly one/);
        assert.equal(fs.existsSync(dest), false);
    }
});
