//go:build darwin && cgo

#import <Foundation/Foundation.h>
#include <stdlib.h>
#include <string.h>

int ofiles_trash_item(const char *source_path, char **trashed_path, char **error_message) {
    @autoreleasepool {
        NSString *path = [NSString stringWithUTF8String:source_path];
        if (path == nil) {
            *error_message = strdup("source path is not valid UTF-8");
            return 0;
        }

        NSURL *source_url = [NSURL fileURLWithPath:path];
        NSURL *resulting_url = nil;
        NSError *error = nil;
        BOOL moved = [[NSFileManager defaultManager] trashItemAtURL:source_url
                                                  resultingItemURL:&resulting_url
                                                              error:&error];
        if (!moved || resulting_url == nil) {
            NSString *description = error.localizedDescription ?: @"the Trash operation returned no URL";
            *error_message = strdup(description.UTF8String);
            return 0;
        }

        const char *resulting_path = resulting_url.path.fileSystemRepresentation;
        if (resulting_path == NULL) {
            *error_message = strdup("the resulting Trash path is not representable as a filesystem path");
            return 0;
        }
        *trashed_path = strdup(resulting_path);
        return *trashed_path != NULL;
    }
}

int ofiles_trash_directory(const char *source_path, char **trash_path, char **error_message) {
    @autoreleasepool {
        NSURL *appropriate_url = [NSURL fileURLWithFileSystemRepresentation:source_path
                                                                 isDirectory:YES
                                                              relativeToURL:nil];
        if (appropriate_url == nil) {
            *error_message = strdup("could not create a file URL for the current path");
            return 0;
        }

        NSError *error = nil;
        NSURL *trash_url = [[NSFileManager defaultManager] URLForDirectory:NSTrashDirectory
                                                                  inDomain:NSUserDomainMask
                                                         appropriateForURL:appropriate_url
                                                                    create:YES
                                                                     error:&error];
        if (trash_url == nil) {
            NSString *description = error.localizedDescription ?: @"the Trash API returned no URL";
            *error_message = strdup(description.UTF8String);
            return 0;
        }

        const char *path = trash_url.path.fileSystemRepresentation;
        if (path == NULL) {
            *error_message = strdup("the Trash directory is not representable as a filesystem path");
            return 0;
        }
        *trash_path = strdup(path);
        return *trash_path != NULL;
    }
}
