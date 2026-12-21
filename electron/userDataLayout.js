// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

'use strict';

const fs = require('fs');
const path = require('path');

// Config file names, newest first. The legacy names keep installations that
// predate the rename to Honey Ledger working.
const CONFIG_FILE_NAMES = ['honey-ledger.ini', 'ratel-ledger.ini', 'hbmoxie.ini'];

// Per-user data directory names used before the rename, newest first.
const LEGACY_USER_DATA_DIR_NAMES = ['Ratel Ledger', 'HB Moxie'];
const MIGRATION_MARKER = '.honey-ledger-migration-incomplete';
// Chromium-generated caches and runtime locks are not ledger data. A new
// Electron instance may have created its own copies before app.whenReady.
const TRANSIENT_ENTRIES = new Set(['Cache', 'Code Cache', 'GPUCache',
    'DawnGraphiteCache', 'DawnWebGPUCache', 'SingletonLock', 'SingletonCookie', 'SingletonSocket']);

// Electron 45 can reject cpSync of an existing destination directory with
// errorOnExist even when no individual file collides. Merge directories
// explicitly and use COPYFILE_EXCL for every regular file.
function copyLegacyTreeWithoutOverwrite(sourceRoot, destinationRoot) {
    function copyEntry(source, destination, topLevel) {
        const sourceStat = fs.lstatSync(source);
        if (sourceStat.isSymbolicLink()) {
            throw new Error('Unexpected symbolic link in legacy data');
        }
        if (sourceStat.isDirectory()) {
            try {
                fs.mkdirSync(destination, { mode: sourceStat.mode & 0o777 });
            } catch (err) {
                if (err.code !== 'EEXIST') throw err;
                const destinationStat = fs.lstatSync(destination);
                if (!destinationStat.isDirectory() || destinationStat.isSymbolicLink()) {
                    throw new Error('Legacy migration directory collision');
                }
            }
            for (const name of fs.readdirSync(source)) {
                if (topLevel && TRANSIENT_ENTRIES.has(name)) continue;
                copyEntry(path.join(source, name), path.join(destination, name), false);
            }
        } else if (sourceStat.isFile()) {
            fs.copyFileSync(source, destination, fs.constants.COPYFILE_EXCL);
        } else {
            throw new Error('Unexpected non-regular entry in legacy data');
        }
    }
    copyEntry(sourceRoot, destinationRoot, true);
}

function findConfigFileName(confDir) {
    for (const fileName of CONFIG_FILE_NAMES) {
        if (fs.existsSync(path.join(confDir, fileName))) {
            return fileName;
        }
    }

    return null;
}

/**
 * Migrate a pre-rename installation without discarding colliding files.
 * An absent destination permits an atomic directory rename. When Electron
 * already created its destination directory, copy without overwriting and
 * retain the complete legacy source. An incomplete merge blocks startup.
 *
 * Returns the legacy directory name that was migrated, or null.
 */
function migrateLegacyUserDataDir(userDataDir) {
    const marker = path.join(userDataDir, MIGRATION_MARKER);
    if (fs.existsSync(marker)) {
        throw new Error('An interrupted legacy-data migration requires recovery. Do not delete either data directory; restore or review them before continuing.');
    }

    if (findConfigFileName(path.join(userDataDir, 'conf')) !== null) {
        return null;
    }

    for (const legacyName of LEGACY_USER_DATA_DIR_NAMES) {
        const legacyUserDataDir = path.join(path.dirname(userDataDir), legacyName);

        if (findConfigFileName(path.join(legacyUserDataDir, 'conf')) === null) {
            continue;
        }

        // Reject linked/non-directory roots before any move or marker write.
        if (!fs.lstatSync(legacyUserDataDir).isDirectory()) {
            throw new Error('Legacy data root is not a regular directory; original data is preserved.');
        }
        if (fs.existsSync(userDataDir) && !fs.lstatSync(userDataDir).isDirectory()) {
            throw new Error('Destination data root is not a regular directory; original data is preserved.');
        }
        if (!fs.existsSync(userDataDir)) {
            fs.renameSync(legacyUserDataDir, userDataDir);
            return legacyName;
        }

        // Fail closed across subsequent launches even if the copy is interrupted
        // after copying the legacy configuration but before copying the database.
        fs.writeFileSync(marker, JSON.stringify({ legacyName }) + '\n', { flag: 'wx', mode: 0o600, flush: true });
        try {
            copyLegacyTreeWithoutOverwrite(legacyUserDataDir, userDataDir);
            // Keep the legacy directory intact as a recovery copy.
            fs.unlinkSync(marker);
            return legacyName;
        } catch (err) {
            throw new Error('Legacy-data migration could not finish. The original data is preserved; startup was stopped to avoid using a partial copy.', { cause: err });
        }
    }

    return null;
}

/**
 * Return the config path to use, renaming a legacy config file to the current
 * name first so the backend finds the user's existing settings.
 */
function adoptLegacyConfigFile(userDataDir) {
    const confDir = path.join(userDataDir, 'conf');
    const currentConfigPath = path.join(confDir, CONFIG_FILE_NAMES[0]);

    if (fs.existsSync(currentConfigPath)) {
        return currentConfigPath;
    }

    for (const legacyName of CONFIG_FILE_NAMES.slice(1)) {
        const legacyConfigPath = path.join(confDir, legacyName);

        if (fs.existsSync(legacyConfigPath)) {
            fs.renameSync(legacyConfigPath, currentConfigPath);
            return currentConfigPath;
        }
    }

    return currentConfigPath;
}


/** Seed a fresh single-user desktop profile without changing the packaged
 * server template or an existing/migrated user configuration. */
function seedDesktopConfig(sourcePath, destinationPath) {
    if (fs.existsSync(destinationPath)) return false;
    const source = fs.readFileSync(sourcePath, 'utf8');
    let section = '';
    let count = 0;
    const configured = source.split(/(\r?\n)/).map(line => {
        const header = line.match(/^\s*\[([^\]]+)\]\s*$/);
        if (header) section = header[1];
        if (section !== 'user') return line;
        const entry = line.match(/^(\s*enable_register\s*=\s*)(true|false)([ \t]*(?:[;#].*)?)$/);
        if (!entry) return line;
        count++;
        return entry[1] + 'false' + entry[3];
    }).join('');
    if (count !== 1) throw new Error('Desktop seed requires exactly one [user] enable_register setting');
    fs.mkdirSync(path.dirname(destinationPath), { recursive: true });
    fs.writeFileSync(destinationPath, configured, { flag: 'wx', mode: 0o600 });
    return true;
}

module.exports = {
    CONFIG_FILE_NAMES,
    MIGRATION_MARKER,
    LEGACY_USER_DATA_DIR_NAMES,
    findConfigFileName,
    migrateLegacyUserDataDir,
    adoptLegacyConfigFile,
    seedDesktopConfig
};
