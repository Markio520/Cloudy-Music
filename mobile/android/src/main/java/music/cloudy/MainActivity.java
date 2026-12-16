package music.cloudy;

import android.app.Activity;
import android.content.ComponentName;
import android.content.Intent;
import android.content.res.Configuration;
import android.net.Uri;
import android.os.Bundle;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.TextView;
import androidx.media3.common.MediaItem;
import androidx.media3.common.Player;
import androidx.media3.session.MediaController;
import androidx.media3.session.SessionToken;
import com.google.common.util.concurrent.ListenableFuture;
import org.gioui.GioView;

public final class MainActivity extends Activity {
    private GioView gio;
    private MediaController controller;
    private ListenableFuture<MediaController> pending;
    private TextView progress;
    private Button choose, toggle;

    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setOnApplyWindowInsetsListener((v, i) -> {
            v.setPadding(i.getSystemWindowInsetLeft(), i.getSystemWindowInsetTop(),
                i.getSystemWindowInsetRight(), i.getSystemWindowInsetBottom());
            return i;
        });
        LinearLayout controls = new LinearLayout(this);
        choose = new Button(this);
        choose.setText("选择本地音频");
        choose.setEnabled(false);
        choose.setOnClickListener(v -> startActivityForResult(
            new Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE)
                .setType("audio/*").putExtra(Intent.EXTRA_LOCAL_ONLY, true), 1));
        controls.addView(choose);
        toggle = new Button(this);
        toggle.setEnabled(false);
        toggle.setOnClickListener(v -> {
            if (controller.isPlaying()) controller.pause();
            else {
                if (controller.getPlaybackState() == Player.STATE_ENDED) controller.seekTo(0);
                controller.play();
            }
        });
        controls.addView(toggle);
        progress = new TextView(this);
        controls.addView(progress);
        root.addView(controls);
        gio = new GioView(this);
        gio.setFocusableInTouchMode(true);
        root.addView(gio, new LinearLayout.LayoutParams(-1, 0, 1));
        setContentView(root);
        SessionToken token = new SessionToken(this, new ComponentName(this, PlaybackService.class));
        pending = new MediaController.Builder(this, token).buildAsync();
        pending.addListener(() -> {
            if (isDestroyed()) return;
            try {
                controller = pending.get();
                choose.setEnabled(true);
                if (started) tick.run();
            } catch (Exception e) {
                progress.setText("服务不可用");
            }
        }, getMainExecutor());
    }

    private boolean started;
    private final Runnable tick = new Runnable() {
        @Override public void run() {
            if (!started || controller == null) return;
            toggle.setEnabled(controller.getCurrentMediaItem() != null);
            toggle.setText(controller.isPlaying() ? "暂停" : "播放");
            progress.setText(controller.getPlayerError() != null ? "播放失败" :
                (controller.getCurrentPosition() / 1000) + " 秒");
            progress.postDelayed(this, 500);
        }
    };

    @Override protected void onActivityResult(int request, int result, Intent data) {
        super.onActivityResult(request, result, data);
        if (request != 1 || result != RESULT_OK || data == null || controller == null) return;
        Uri uri = data.getData();
        if (uri == null || !"content".equals(uri.getScheme())) return;
        controller.setMediaItem(MediaItem.fromUri(uri));
        controller.prepare();
        controller.play();
    }

    @Override public void onStart() {
        super.onStart();
        gio.start();
        started = true;
        tick.run();
    }

    @Override public void onStop() {
        started = false;
        progress.removeCallbacks(tick);
        gio.stop();
        super.onStop();
    }

    @Override public void onResume() { super.onResume(); gio.resume(); }
    @Override public void onPause() { gio.pause(); super.onPause(); }
    @Override public void onConfigurationChanged(Configuration c) {
        super.onConfigurationChanged(c);
        gio.configurationChanged();
    }
    @Override public void onBackPressed() { if (!gio.backPressed()) super.onBackPressed(); }
    @Override public void onDestroy() {
        MediaController.releaseFuture(pending);
        gio.destroy();
        super.onDestroy();
    }
}
