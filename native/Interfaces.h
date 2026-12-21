// Declarations used only during cross-compilation. On macOS the application
// uses the declarations in the Cocoa and WebKit SDKs directly.
#include <objc/NSObject.h>
#include <objc/objc.h>
typedef struct { double x,y; } NSPoint;
typedef struct { double width,height; } NSSize;
typedef struct { NSPoint origin; NSSize size; } NSRect;
#define NSMakeRect(x,y,w,h) ((NSRect){{x,y},{w,h}})
#define NSMakeSize(w,h) ((NSSize){w,h})
#define NSWindowStyleMaskTitled 1
#define NSWindowStyleMaskClosable 2
#define NSWindowStyleMaskMiniaturizable 4
#define NSWindowStyleMaskResizable 8
#define NSBackingStoreBuffered 2
#define NSApplicationActivationPolicyRegular 0
#define NSViewWidthSizable 2
#define NSViewHeightSizable 16
#define NSModalResponseOK 1
#define NSUTF8StringEncoding 4
#define NSDataWritingAtomic 1
#define WKNavigationActionPolicyCancel 0
#define WKNavigationActionPolicyAllow 1
#define WKNavigationTypeLinkActivated 0
#define NSTerminateNow 1
#define NSTerminateLater 2
#define NSAlertSecondButtonReturn 1001
typedef NSUInteger NSApplicationTerminateReply;
typedef NSInteger WKNavigationActionPolicy;
@class NSString,NSError,NSURL,NSArray,NSData,NSMenu,NSMenuItem,WKWebView,NSWindow,NSTimer,WKNavigationAction,WKNavigation,WKFrameInfo,WKOpenPanelParameters,WKScriptMessage,NSRunningApplication,WKWebsiteDataStore,WKContentWorld;
@protocol NSWindowDelegate @end
@protocol NSApplicationDelegate @end
@protocol WKUIDelegate @end
@protocol WKNavigationDelegate @end
@protocol WKScriptMessageHandler @end
@interface NSNotification:NSObject @end
@interface NSString:NSObject
- (BOOL)isEqualToString:(NSString*)s;
- (BOOL)hasPrefix:(NSString*)s;
- (NSString*)stringByAppendingPathComponent:(NSString*)comp;
- (NSString*)stringByAppendingString:(NSString*)s;
- (NSString*)lastPathComponent;
- (NSString*)pathExtension;
- (NSString*)lowercaseString;
- (NSUInteger)length;
- (unsigned short)characterAtIndex:(NSUInteger)i;
- (NSString*)stringByExpandingTildeInPath;
- (instancetype)initWithBytes:(const void*)p length:(NSUInteger)len encoding:(NSUInteger)e;
@end
@interface NSArray : NSObject
+ (instancetype)arrayWithObjects:(const id[])objects count:(NSUInteger)count;
- (NSUInteger)count;
- (BOOL)containsObject:(id)object;
- (id)objectAtIndexedSubscript:(NSUInteger)idx;
@end
@interface NSDictionary : NSObject
+ (instancetype)dictionaryWithObjects:(const id[])objects forKeys:(const id[])keys count:(NSUInteger)count;
- (id)objectForKeyedSubscript:(id)k;
@end
@interface NSNumber : NSObject
+ (NSNumber*)numberWithBool:(BOOL)value;
@end
@interface NSError:NSObject
- (NSInteger)code;
- (NSString*)domain;
- (NSString*)localizedDescription;
@end
@interface NSURL:NSObject
+ (instancetype)URLWithString:(NSString*)s;
+ (instancetype)fileURLWithPath:(NSString*)s;
- (NSString*)absoluteString;
- (NSString*)path;
- (BOOL)isFileURL;
- (NSURL*)URLByResolvingSymlinksInPath;
@end
@interface NSURLRequest:NSObject
+ (instancetype)requestWithURL:(NSURL*)u;
- (NSURL*)URL;
@end
@interface NSBundle:NSObject
+ (instancetype)mainBundle;
+ (instancetype)bundleWithURL:(NSURL*)url;
- (NSString*)bundlePath;
- (NSString*)bundleIdentifier;
@end
@interface NSApplication:NSObject
+ (instancetype)sharedApplication;
- (BOOL)setActivationPolicy:(NSInteger)n;
- (void)setDelegate:(id)d;
- (void)setMainMenu:(NSMenu*)m;
- (void)activateIgnoringOtherApps:(BOOL)active;
- (void)run;
- (void)terminate:(id)sender;
- (void)replyToApplicationShouldTerminate:(BOOL)b;
@end
@interface NSMenu:NSObject
- (instancetype)initWithTitle:(NSString*)s;
- (NSMenuItem*)addItemWithTitle:(NSString*)title action:(SEL)a keyEquivalent:(NSString*)k;
- (void)addItem:(NSMenuItem*)i;
@end
@interface NSMenuItem:NSObject
+ (instancetype)separatorItem;
- (void)setSubmenu:(NSMenu*)m;
@end
@interface NSAlert:NSObject
- (id)addButtonWithTitle:(NSString*)title;
- (void)setMessageText:(NSString*)s;
- (void)setInformativeText:(NSString*)s;
- (NSInteger)runModal;
@end
@interface NSView:NSObject
- (NSRect)bounds;
- (void)setAutoresizingMask:(NSUInteger)mask;
@end
@interface NSWindow:NSObject
- (instancetype)initWithContentRect:(NSRect)r styleMask:(NSUInteger)m backing:(NSUInteger)b defer:(BOOL)flag;
- (void)setTitle:(NSString*)s;
- (void)setMinSize:(NSSize)s;
- (void)setContentView:(NSView*)v;
- (NSView*)contentView;
- (void)makeKeyAndOrderFront:(id)sender;
- (void)setReleasedWhenClosed:(BOOL)f;
- (void)center;
- (BOOL)setFrameAutosaveName:(NSString*)n;
- (BOOL)makeFirstResponder:(id)obj;
- (void)setDelegate:(id)obj;
@end
@interface NSSavePanel:NSWindow
+ (instancetype)savePanel;
- (void)setNameFieldStringValue:(NSString*)s;
- (NSInteger)runModal;
- (NSURL*)URL;
@end
@interface NSOpenPanel:NSSavePanel
+ (instancetype)openPanel;
- (void)setCanChooseDirectories:(BOOL)b;
- (void)setCanChooseFiles:(BOOL)b;
- (void)setAllowsMultipleSelection:(BOOL)b;
- (NSArray*)URLs;
@end
@interface NSWorkspaceOpenConfiguration:NSObject
+ (instancetype)configuration;
@end
@interface NSWorkspace:NSObject
+ (instancetype)sharedWorkspace;
- (BOOL)openURL:(NSURL*)url;
- (NSArray*)URLsForApplicationsWithBundleIdentifier:(NSString*)identifier;
- (void)openApplicationAtURL:(NSURL*)u configuration:(NSWorkspaceOpenConfiguration*)configuration completionHandler:(void(^)(NSRunningApplication*,NSError*))done;
@end
@interface NSData:NSObject
+ (instancetype)dataWithBytes:(const void*)bytes length:(NSUInteger)length;
- (NSUInteger)length;
- (const void*)bytes;
- (NSData*)base64EncodedDataWithOptions:(NSUInteger)options;
- (instancetype)initWithBase64EncodedString:(NSString*)s options:(NSUInteger)opt;
- (BOOL)writeToURL:(NSURL*)url options:(NSUInteger)opt error:(NSError**)e;
@end
@interface NSFileHandle:NSObject
- (int)fileDescriptor;
- (void)closeFile;
@end
@interface NSPipe:NSObject
+ (instancetype)pipe;
- (NSFileHandle*)fileHandleForReading;
- (NSFileHandle*)fileHandleForWriting;
@end
@interface NSTask:NSObject
- (void)setExecutableURL:(NSURL*)url;
- (void)setArguments:(NSArray*)args;
- (void)setStandardOutput:(id)pipe;
- (void)setStandardInput:(id)pipe;
- (BOOL)launchAndReturnError:(NSError**)error;
- (BOOL)isRunning;
- (void)terminate;
@end
@interface NSTimer:NSObject
+ (instancetype)scheduledTimerWithTimeInterval:(double)ti target:(id)t selector:(SEL)sel userInfo:(id)info repeats:(BOOL)b;
- (void)invalidate;
@end
@interface WKUserContentController:NSObject
- (void)addScriptMessageHandler:(id)handler name:(NSString*)name;
@end
@interface WKWebViewConfiguration:NSObject
- (WKUserContentController*)userContentController;
- (void)setWebsiteDataStore:(WKWebsiteDataStore*)store;
@end
@interface WKWebsiteDataStore:NSObject
+ (instancetype)nonPersistentDataStore;
@end
@interface WKContentWorld:NSObject
+ (instancetype)pageWorld;
@end
@interface WKWebView:NSView
- (instancetype)initWithFrame:(NSRect)r configuration:(WKWebViewConfiguration*)config;
- (void)setNavigationDelegate:(id)obj;
- (void)setUIDelegate:(id)obj;
- (WKNavigation*)loadRequest:(NSURLRequest*)r;
- (void)evaluateJavaScript:(NSString*)s completionHandler:(void(^)(id,NSError*))handler;
- (void)callAsyncJavaScript:(NSString*)s arguments:(NSDictionary*)args inFrame:(WKFrameInfo*)f inContentWorld:(WKContentWorld*)world completionHandler:(void(^)(id,NSError*))completion;
- (NSURL*)URL;
@end
@interface WKNavigationAction:NSObject
- (NSURLRequest*)request;
- (NSInteger)navigationType;
- (WKFrameInfo*)targetFrame;
@end
@interface WKScriptMessage:NSObject
- (id)body;
- (WKFrameInfo*)frameInfo;
- (WKWebView*)webView;
@end
@interface WKFrameInfo:NSObject
- (BOOL)isMainFrame;
@end
@interface WKOpenPanelParameters:NSObject
- (BOOL)allowsMultipleSelection;
@end
// Security.framework ABI for the optional local encryption-key vault.
typedef int OSStatus;
typedef const void *CFTypeRef;
typedef const struct __CFDictionary *CFDictionaryRef;
typedef const struct __CFString *CFStringRef;
typedef const struct __SecRandom *SecRandomRef;
extern const SecRandomRef kSecRandomDefault;
extern const CFStringRef kSecClass, kSecClassGenericPassword, kSecAttrAccount,
    kSecAttrService, kSecMatchLimit, kSecMatchLimitOne, kSecReturnData, kSecValueData;
extern OSStatus SecItemCopyMatching(CFDictionaryRef query, CFTypeRef *result);
extern OSStatus SecItemAdd(CFDictionaryRef attributes, CFTypeRef *result);
extern int SecRandomCopyBytes(SecRandomRef rnd, size_t count, void *bytes);
#define errSecItemNotFound (-25300)
#define errSecUserCanceled (-128)
#define errSecAuthFailed (-25293)
#define errSecInteractionNotAllowed (-25308)
