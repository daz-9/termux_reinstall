import java.io.File;
import java.io.FileOutputStream;
import java.io.OutputStream;
import java.lang.reflect.Constructor;
import java.lang.reflect.Method;
import java.util.List;

/**
 * Extracts active MediaSession album artwork via Android's media_session Binder
 * service using pure Java reflection (no compile-time android.jar required).
 *
 * Usage: MediaArtHelper <out_path> [preferred_pkg]
 * Prints: OK:<out_path> | URI:<http_url> | NONE
 */
public class MediaArtHelper {
    private static final String[] BITMAP_KEYS = {
        "android.media.metadata.ALBUM_ART",
        "android.media.metadata.ART",
        "android.media.metadata.DISPLAY_ICON",
    };

    private static final String[] URI_KEYS = {
        "android.media.metadata.ALBUM_ART_URI",
        "android.media.metadata.ART_URI",
        "android.media.metadata.DISPLAY_ICON_URI",
    };

    private static Object getSessionManager() throws Exception {
        Class<?> smClass = Class.forName("android.os.ServiceManager");
        Method getService = smClass.getMethod("getService", String.class);
        Object binder = getService.invoke(null, "media_session");
        if (binder == null) {
            return null;
        }
        Class<?> stubClass = Class.forName("android.media.session.ISessionManager$Stub");
        Class<?> iBinderClass = Class.forName("android.os.IBinder");
        Method asIface = stubClass.getMethod("asInterface", iBinderClass);
        return asIface.invoke(null, binder);
    }

    @SuppressWarnings("unchecked")
    private static List<Object> getSessions(Object mgr) throws Exception {
        Class<?> compNameClass = Class.forName("android.content.ComponentName");
        Method getSessionsMethod = mgr.getClass().getMethod("getSessions", compNameClass, int.class);
        try {
            return (List<Object>) getSessionsMethod.invoke(mgr, null, -2);
        } catch (Throwable t) {
            return (List<Object>) getSessionsMethod.invoke(mgr, null, 0);
        }
    }

    private static Object getBitmap(Object metadata, Method getBitmapMethod) {
        for (String key : BITMAP_KEYS) {
            try {
                Object bmp = getBitmapMethod.invoke(metadata, key);
                if (bmp != null) {
                    return bmp;
                }
            } catch (Throwable ignored) {
            }
        }
        return null;
    }

    private static String getUri(Object metadata, Method getStringMethod) {
        for (String key : URI_KEYS) {
            try {
                Object val = getStringMethod.invoke(metadata, key);
                if (val instanceof String) {
                    String s = ((String) val).trim();
                    if (s.startsWith("http://") || s.startsWith("https://")) {
                        return s;
                    }
                }
            } catch (Throwable ignored) {
            }
        }
        return null;
    }

    private static Object renderRoundedSquare(Object srcBmp) throws Exception {
        Class<?> bmpClass = Class.forName("android.graphics.Bitmap");
        Method getWidth = bmpClass.getMethod("getWidth");
        Method getHeight = bmpClass.getMethod("getHeight");
        int w = (Integer) getWidth.invoke(srcBmp);
        int h = (Integer) getHeight.invoke(srcBmp);
        if (w <= 0 || h <= 0) {
            return srcBmp;
        }

        int side = Math.min(w, h);
        Object square = srcBmp;
        if (w != h) {
            int x = (w - side) / 2;
            int y = (h - side) / 2;
            Method crop = bmpClass.getMethod("createBitmap", bmpClass, int.class, int.class, int.class, int.class);
            square = crop.invoke(null, srcBmp, x, y, side, side);
        }

        int target = Math.min(side, 384);
        Object scaled = square;
        if (side != target) {
            Method scale = bmpClass.getMethod("createScaledBitmap", bmpClass, int.class, int.class, boolean.class);
            scaled = scale.invoke(null, square, target, target, true);
        }

        @SuppressWarnings({"unchecked", "rawtypes"})
        Class<? extends Enum> cfgClass = (Class<? extends Enum>) Class.forName("android.graphics.Bitmap$Config");
        Object argb8888 = Enum.valueOf(cfgClass, "ARGB_8888");
        Method createEmpty = bmpClass.getMethod("createBitmap", int.class, int.class, cfgClass);
        Object outBmp = createEmpty.invoke(null, target, target, argb8888);

        Class<?> canvasClass = Class.forName("android.graphics.Canvas");
        Constructor<?> canvasCtor = canvasClass.getConstructor(bmpClass);
        Object canvas = canvasCtor.newInstance(outBmp);

        Class<?> paintClass = Class.forName("android.graphics.Paint");
        Object paint = paintClass.getConstructor(int.class).newInstance(1); // ANTI_ALIAS_FLAG
        paintClass.getMethod("setFilterBitmap", boolean.class).invoke(paint, true);

        Class<?> rectFClass = Class.forName("android.graphics.RectF");
        Object rectF = rectFClass.getConstructor(float.class, float.class, float.class, float.class)
            .newInstance(0f, 0f, (float) target, (float) target);

        Class<?> pathClass = Class.forName("android.graphics.Path");
        Object path = pathClass.getConstructor().newInstance();
        @SuppressWarnings({"unchecked", "rawtypes"})
        Class<? extends Enum> dirClass = (Class<? extends Enum>) Class.forName("android.graphics.Path$Direction");
        Object cw = Enum.valueOf(dirClass, "CW");
        float radius = target * 0.16f;
        pathClass.getMethod("addRoundRect", rectFClass, float.class, float.class, dirClass)
            .invoke(path, rectF, radius, radius, cw);

        canvasClass.getMethod("clipPath", pathClass).invoke(canvas, path);
        canvasClass.getMethod("drawBitmap", bmpClass, float.class, float.class, paintClass)
            .invoke(canvas, scaled, 0f, 0f, paint);

        return outBmp;
    }

    private static void savePng(Object bmp, String outPath) throws Exception {
        Class<?> bmpClass = Class.forName("android.graphics.Bitmap");
        @SuppressWarnings({"unchecked", "rawtypes"})
        Class<? extends Enum> fmtClass = (Class<? extends Enum>) Class.forName("android.graphics.Bitmap$CompressFormat");
        Object pngFmt = Enum.valueOf(fmtClass, "PNG");
        Method compress = bmpClass.getMethod("compress", fmtClass, int.class, OutputStream.class);

        File outFile = new File(outPath);
        File parent = outFile.getParentFile();
        if (parent != null && !parent.exists()) {
            parent.mkdirs();
        }
        File tmpFile = new File(outPath + ".tmp");
        try (FileOutputStream fos = new FileOutputStream(tmpFile)) {
            boolean ok = (Boolean) compress.invoke(bmp, pngFmt, 95, fos);
            if (!ok) {
                throw new IllegalStateException("Bitmap.compress returned false");
            }
        }
        if (!tmpFile.renameTo(outFile)) {
            throw new IllegalStateException("rename failed: " + outPath);
        }
        outFile.setReadable(true, false);
    }

    public static void main(String[] args) {
        if (args.length < 1 || args[0].isEmpty()) {
            System.out.println("NONE");
            return;
        }
        String outPath = args[0];
        String preferredPkg = args.length >= 2 ? args[1] : "";

        try {
            Object mgr = getSessionManager();
            if (mgr == null) {
                System.out.println("NONE");
                return;
            }
            List<Object> tokens = getSessions(mgr);
            if (tokens == null || tokens.isEmpty()) {
                System.out.println("NONE");
                return;
            }

            Class<?> tokenClass = Class.forName("android.media.session.MediaSession$Token");
            Method getBinder = tokenClass.getMethod("getBinder");
            Class<?> ctrlClass = Class.forName("android.media.session.ISessionController");
            Method getPkg = ctrlClass.getMethod("getPackageName");
            Method getPlaybackState = ctrlClass.getMethod("getPlaybackState");
            Method getMetadata = ctrlClass.getMethod("getMetadata");
            Class<?> pbStateClass = Class.forName("android.media.session.PlaybackState");
            Method getState = pbStateClass.getMethod("getState");
            Class<?> metaClass = Class.forName("android.media.MediaMetadata");
            Method getBitmapMethod = metaClass.getMethod("getBitmap", String.class);
            Method getStringMethod = metaClass.getMethod("getString", String.class);

            Object bestBmp = null;
            String bestUri = null;
            int bestScore = -1;

            for (Object token : tokens) {
                if (token == null) continue;
                Object ctrl = getBinder.invoke(token);
                if (ctrl == null) continue;

                Object meta = getMetadata.invoke(ctrl);
                if (meta == null) continue;

                Object bmp = getBitmap(meta, getBitmapMethod);
                String uri = bmp == null ? getUri(meta, getStringMethod) : null;
                if (bmp == null && uri == null) continue;

                String pkg = "";
                try {
                    Object p = getPkg.invoke(ctrl);
                    if (p instanceof String) pkg = (String) p;
                } catch (Throwable ignored) {
                }

                int stateCode = 0;
                try {
                    Object pb = getPlaybackState.invoke(ctrl);
                    if (pb != null) stateCode = (Integer) getState.invoke(pb);
                } catch (Throwable ignored) {
                }

                int score = (bmp != null ? 10000 : 1000)
                    + (stateCode == 3 ? 500 : 0)
                    + (!preferredPkg.isEmpty() && preferredPkg.equals(pkg) ? 200 : 0)
                    + (pkg.contains("spotify") ? 50 : 0);

                if (score > bestScore) {
                    bestScore = score;
                    bestBmp = bmp;
                    bestUri = uri;
                }
            }

            if (bestBmp != null) {
                Object rounded = renderRoundedSquare(bestBmp);
                savePng(rounded, outPath);
                System.out.println("OK:" + outPath);
                return;
            }
            if (bestUri != null) {
                System.out.println("URI:" + bestUri);
                return;
            }
        } catch (Throwable t) {
            System.err.println("MediaArtHelper error: " + t);
        }
        System.out.println("NONE");
    }
}
