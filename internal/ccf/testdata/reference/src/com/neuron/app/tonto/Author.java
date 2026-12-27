package com.neuron.app.tonto;

import java.awt.Dimension;
import java.awt.Point;
import java.lang.reflect.Method;
import java.nio.file.Files;
import java.nio.file.Paths;
import java.util.GregorianCalendar;

/** Authors the RU940 example with Tonto's object model and writer. */
public class Author
{
	private static final int W = 36, H = 20;
	private static final int[] GRAY = {0xff000000, 0xff505050, 0xffb0b0b0, 0xffffffff};

	public static void main(String args[]) throws Exception
	{
		CCF ccf = new CCF(ProntoModel.getModel(ProntoModel.RU940));
		ccf.setVersionString("Prontosaurus RU940 example");
		ccf.setModifiedDate(new GregorianCalendar(2001, 1, 3, 4, 5, 6).getTime());

		CCFIcon normal = icon(false);
		CCFIcon pressed = icon(true);

		CCFDevice tv = ccf.createDevice("TV");
		ccf.appendDevice(tv);
		CCFDevice dvd = ccf.createDevice("DVD");
		ccf.appendDevice(dvd);
		CCFDevice macros = ccf.createDevice("Macros");
		ccf.appendMacroDevice(macros);

		CCFPanel transport = dvd.createPanel("Transport");
		dvd.addPanel(transport);
		CCFButton play = transport.createButton("Play");
		look(play, 20, 30, normal, pressed);
		play.appendAction(new ActionIRCode(ccf.createIRCode(nec(0x5b, 0x10))));
		transport.addButton(play);

		CCFPanel main = tv.createPanel("Main");
		tv.addPanel(main);
		CCFButton power = main.createButton("Power");
		look(power, 10, 12, normal, pressed);
		power.setIDTag("pwr");
		power.appendAction(new ActionIRCode(ccf.createIRCode(nec(0x5a, 0x01))));
		power.appendAction(new ActionDelay(750));
		power.appendAction(new ActionAliasButton(play));
		main.addButton(power);

		CCFFrame keys = main.createFrame("Keys");
		keys.setLocation(new Point(8, 60));
		keys.setSize(new Dimension(224, 150));
		keys.setFont(CCFFont.SIZE_12);
		main.addFrame(keys);
		CCFFrame inner = keys.createFrame("Inner");
		inner.setLocation(new Point(12, 40));
		inner.setSize(new Dimension(120, 80));
		inner.setFont(CCFFont.SIZE_8);
		inner.setForeground(CCFColor.getNamedColor(CCFColor.WHITE, false));
		inner.setBackground(CCFColor.getNamedColor(CCFColor.BLACK, false));
		keys.addFrame(inner);
		CCFButton mute = inner.createButton("Mute");
		mute.setLocation(new Point(5, 7));
		mute.setSize(new Dimension(70, 30));
		mute.appendAction(new ActionIRCode(ccf.createIRCode(nec(0x5a, 0x02))));
		inner.addButton(mute);

		CCFActionList volumeUp = new CCFActionList();
		volumeUp.appendAction(new ActionIRCode(ccf.createIRCode(nec(0x5a, 0x03))));
		tv.keyVolUp = volumeUp;

		CCFPanel home = ccf.getFirstHomeDevice().getFirstPanel();
		CCFButton goTV = home.createButton("Go to TV");
		goTV.setLocation(new Point(60, 90));
		goTV.setSize(new Dimension(120, 40));
		goTV.setFont(CCFFont.SIZE_16);
		goTV.appendAction(new ActionJumpPanel(main, false));
		home.addButton(goTV);

		CCFPanel evening = macros.createPanel("Evening");
		macros.addPanel(evening);
		CCFButton watch = evening.createButton("Watch DVD");
		watch.setLocation(new Point(50, 80));
		watch.setSize(new Dimension(140, 30));
		watch.appendAction(new ActionAliasButton(power));
		watch.appendAction(new ActionDelay(2000));
		watch.appendAction(new ActionAliasButton(play));
		evening.addButton(watch);

		byte valid[] = ccf.encode();
		Files.write(Paths.get(args[0]), valid);

		// Point one icon pointer outside the file, then correct the CRC so that
		// the pointer is the only defect.
		int field = play.getFilePosition() + 26;
		byte bad[] = valid.clone();
		bad[field] = 0;
		bad[field + 1] = 1;
		bad[field + 2] = 0;
		bad[field + 3] = 0;
		int crcPos = ccf.header().crc1Pos;
		int crc = new CRC16(bad, 0, crcPos).getValue();
		bad[crcPos] = (byte)(crc >> 8);
		bad[crcPos + 1] = (byte)crc;
		Files.write(Paths.get(args[1]), bad);
	}

	private static void look(CCFButton b, int x, int y, CCFIcon normal, CCFIcon pressed)
	{
		b.setLocation(new Point(x, y));
		b.setFont(CCFFont.SIZE_10);
		CCFIconSet set = b.getIconSet();
		set.setIcon(CCFIconSet.ACTIVE_UNSELECTED, normal);
		set.setIcon(CCFIconSet.ACTIVE_SELECTED, pressed);
		set.setForeground(CCFIconSet.ACTIVE_UNSELECTED, CCFColor.getNamedColor(CCFColor.BLACK, false));
		set.setBackground(CCFIconSet.ACTIVE_UNSELECTED, CCFColor.getNamedColor(CCFColor.LIGHT_GRAY, false));
		set.setForeground(CCFIconSet.ACTIVE_SELECTED, CCFColor.getNamedColor(CCFColor.WHITE, false));
		set.setBackground(CCFIconSet.ACTIVE_SELECTED, CCFColor.getNamedColor(CCFColor.BLACK, false));
		b.setIconSet(set);
	}

	// Border, diagonal and filled block. The pressed image inverts the levels
	// and is compressed. CCFIcon.create needs a display, so this calls the
	// private encoder that CCFIcon.create uses.
	private static CCFIcon icon(boolean pressed) throws Exception
	{
		int img[] = new int[W * H];
		for (int y = 0; y < H; y++)
		{
			for (int x = 0; x < W; x++)
			{
				int level = 3;
				if (x == 0 || y == 0 || x == W - 1 || y == H - 1) { level = 0; }
				else if (x == y) { level = 1; }
				else if (x >= 24 && x < 32 && y >= 6 && y < 14) { level = 2; }
				img[y * W + x] = GRAY[pressed ? 3 - level : level];
			}
		}
		CCFIcon icon = new CCFIcon();
		Method m = CCFIcon.class.getDeclaredMethod(
			"create4Color", int.class, int.class, int[].class, boolean.class);
		m.setAccessible(true);
		m.invoke(icon, W, H, img, pressed);
		return icon;
	}

	// NEC frame as learned Pronto Hex, carrier word 0x006d: 34 pairs once,
	// then a 2 pair repeat burst.
	private static String nec(int address, int command)
	{
		StringBuilder s = new StringBuilder("0000 006d 0022 0002 015a 00ad");
		int bits = address | (~address & 0xff) << 8 | command << 16 | (~command & 0xff) << 24;
		for (int i = 0; i < 32; i++)
		{
			s.append((bits >> i & 1) == 1 ? " 0016 0041" : " 0016 0016");
		}
		return s.append(" 0016 05f7 015a 0057 0016 0e6c").toString();
	}
}
